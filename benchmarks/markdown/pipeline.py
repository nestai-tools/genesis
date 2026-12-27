#!/usr/bin/env python3
"""Compare two Genesis binaries on an isolated, synthetic, four-page PDF."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

HERE = Path(__file__).resolve().parent
PDF = HERE / "latarnia.pdf"
QUESTION = "Kiedy można podnieść limit dojazdów?"


def read(path):
    native = path.with_suffix(".gfb")
    if native.exists():
        return client.decode(native.read_bytes())
    return json.loads(path.read_bytes())


def check(value, error):
    if not value:
        raise ValueError(error)


def semantic_hash(root, change, manifest, pages):
    """Match actual facts and their endpoints independently of generated UUIDs."""
    versions = list((root / "knowledge/temporal").glob("*/report.*"))
    check(len(versions) == 1, "expected one timeline")
    timeline = read(versions[0])
    refs = {}

    def plain(x):
        if isinstance(x, dict):
            return {k: plain(v) for k, v in x.items() if k not in ("id", "at")}
        if isinstance(x, list):
            return [plain(v) for v in x]
        return refs.get(x, x)

    def fingerprint(x):
        return hashlib.sha256(json.dumps(x, sort_keys=True, ensure_ascii=False).encode()).hexdigest()

    result = {"blocks": manifest["blocks"], "sections": manifest["sections"]}
    for kind in ("artifacts", "evidence", "mentions", "relations", "assertions", "events", "links"):
        ids = []
        for record in (timeline if kind in ("events", "links") else change)[kind]:
            if kind in ("events", "links"):
                ref = record["source"]
                text = pages[ref["fragment"] - 1][ref["start_byte"]:ref["end_byte"]]
                check(text == ref["quote"].encode(), "wrong temporal citation")
            tag = fingerprint(plain(record))
            refs[record["id"]] = tag
            ids.append(tag)
        result[kind] = sorted(ids)
    return fingerprint(result)


def inspect_run(directory):
    root = directory / "test"
    source = root / "sources/latarnia"
    docs = root / "documents/latarnia"
    manifest = read(docs / "manifest.json")
    extraction = read(source / "extraction.json")
    pages = [f["text"].encode() for f in extraction["fragments"]]
    report = read(docs / "validation.json")
    pdf_sha = hashlib.sha256(PDF.read_bytes()).hexdigest()
    check(extraction["page_count"] == 4 and len(pages) == 4, "expected 4 pages")
    check(manifest["run"]["source_sha256"] == pdf_sha, "wrong PDF revision")
    check(report["covered_bytes"] == report["source_bytes"] == sum(map(len, pages)), "incomplete text")
    cursors = [0] * len(pages)
    for i, block in enumerate(manifest["blocks"], 1):
        page = block["fragment"] - 1
        start, end = block["start_byte"], block["end_byte"]
        check(0 <= page < len(pages) and block["id"] == i and
              cursors[page] == start < end <= len(pages[page]), f"gap or overlap at block {i}")
        cursors[page] = end
    check(cursors == list(map(len, pages)), "missing tail of page")
    changes = [p for p in (root / "knowledge/changes").iterdir() if p.suffix in {".json", ".gfb"}]
    check(len(changes) == 1, "expected one proposal")
    change = read(changes[0])
    check(hashlib.sha256(changes[0].read_bytes()).hexdigest() == changes[0].stem and
          change["structure_sha256"] == manifest["structure_sha256"] == report["structure_sha256"],
          "proposal does not match the structure")
    citations = set()
    for ref in change["evidence"]:
        quote = ref["quote"].encode()
        start, end = ref["start_byte"], ref["end_byte"]
        check(ref["source_sha256"] == pdf_sha and ref["document_id"] == "latarnia" and ref["revision"] == 1
              and any(b["fragment"] == ref["fragment"] and b["start_byte"] <= start < end <= b["end_byte"]
                      for b in manifest["blocks"]) and quote == pages[ref["fragment"] - 1][start:end],
              f"invalid evidence {ref['id']}")
        citations.add(ref["id"])
    check(len(citations) == len(change["evidence"]) > 0, "missing or duplicate evidence")
    for kind in ("mentions", "relations", "assertions"):
        check(all(row["evidence"] in citations for row in change[kind]), f"invalid {kind} reference")
    final = read(directory / "final.json")
    check(final["status"] == "ready" and final["pending_steps"] == 0, "unfinished run")
    values = ["".join(a["value"].casefold().split()) for a in change["assertions"]]
    # A presence check for values, not an assessment of every semantic relation.
    expected = ["15000", "12000", "7500", "3900", "600", "900", "3600", "2027-03-04",
                "2027-03-18", "2027-04-10", "2027-06-30", "14dni", "pisemn", "przedzakupembiletów"]

    def contains_value(v):
        pattern = r"(?<!\d)" + re.escape(v) + r"(?!\d)" if v.isdigit() else re.escape(v)
        return any(re.search(pattern, a) for a in values)

    missing = [v for v in expected if not contains_value(v)]
    early = read(directory / "ask-early.json")
    sections = [(s["first"], s["last"], s["kind"]) for s in manifest["sections"]]
    return {
        "text_bytes": report["covered_bytes"], "blocks": report["blocks"], "sections": sections,
        "layout_items": [len(s.get("layout", [])) for s in manifest["sections"]],
        "projection_pages": final["projections"]["pages"],
        "structure_sha256": report["structure_sha256"], "proposal_sha256": changes[0].stem,
        "text_sha256": hashlib.sha256(b"".join(pages)).hexdigest(),
        "semantic_sha256": semantic_hash(root, change, manifest, pages),
        "counts": final["counts"], "verified_quotes": len(citations),
        "events": final["events"], "links": final["temporal_links"],
        "values_found": len(expected) - len(missing), "missing_values": missing,
        "early_ask": early.get("reason") or early["stage"],
        "early_blocks": [h["block"] for h in read(directory / "early.json")["hits"] if h["kind"] == "block"],
    }


def run(args, variant, directory):
    directory.mkdir()
    root = directory / "test"
    config = directory / "config/genesis"
    config.mkdir(parents=True)
    (config / "config.json").write_text(json.dumps({
        "version": 1, "mode": "ai", "provider": "codex",
        "language": "pl", "auto_start": False,
    }))
    env = dict(os.environ, XDG_CONFIG_HOME=str(config.parent), XDG_DATA_HOME=str(directory / "data"),
               XDG_CACHE_HOME=str(directory / "cache"))
    env.pop("GENESIS_INDEX_ENV", None)
    fixture = directory / "fixture"
    fixture.mkdir()
    shutil.copyfile(HERE / "replay.py", fixture / "codex")
    (fixture / "codex").chmod(0o700)
    shutil.copytree(HERE / "replies", fixture / "replies")
    env["PATH"] = str(fixture) + os.pathsep + env["PATH"]
    check(shutil.which("codex", path=env["PATH"]) == str(fixture / "codex"),
          "offline provider is not executable, refusing to invoke a real provider")
    binary = getattr(args, variant)
    native = variant == "after"
    protocol = "--flatbuffers" if native else "--json"
    times = {}

    def cli(key, *cmd):
        begin = time.monotonic()
        result = subprocess.run([binary, *cmd], cwd=directory if key == "init" else root,
                                env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120)
        times[key] = round(time.monotonic() - begin, 4)
        ext = ".txt" if key == "init" else ".gfb" if native else ".json"
        output = directory / (key + ext)
        output.write_bytes(result.stdout)
        (directory / (key + ".err")).write_bytes(result.stderr)
        if result.returncode:
            raise RuntimeError(f"{directory} {key} failed:{result.stderr.decode()[-800:]}")
        if key != "init":
            return read(output)

    common = ["--provider", "codex", "--model", "gpt-6.2-sol", "--effort", "medium",
              "--language", "pl", "--workers", "4", protocol]
    cli("init", "init", "test")
    cli("schema", "schema", "use", "grants", protocol)
    cli("add", "add", PDF, "--id", "latarnia", protocol)
    cli("structure", "process", "--until", "structure", *common)
    if native:
        initial = cli("index", "project", "sqlite", "--status", protocol)
        check(initial["documents"] == 1 and initial["blocks"] == 43, "missing structure projection")
    cli("early", "retrieve", "biblioteka wyspiarska", protocol, "--markdown" if native else "--draft")
    prepared = cli("ask-early", "ask", QUESTION, "--prepare", *(["--markdown", protocol] if native else []))
    if native:
        quote = "Musi uzyskać pisemną zgodę fundacji przed zakupem biletów."
        answer = directory / "early-answer.gfb"
        client.write_frame(answer, dict(status="answered", claims=[
            dict(text="Przed zakupem biletów potrzebna jest pisemna zgoda fundacji.",
                 citations=[dict(source=1, quote=quote)])]))
        sha = hashlib.sha256(PDF.read_bytes()).hexdigest()
        signature = hashlib.sha256(f"latarnia\t{sha}\n".encode()).hexdigest()
        reply = cli("ask-submit", "ask", QUESTION, "--markdown", "--ticket", prepared["task"]["ticket"],
                    "--submit", answer, protocol, "--expect-sources", signature)
        proof = reply["sources"][0]
        check(reply["draft"] and proof["draft"] and proof["block"] == 38 and proof["quote"] == quote
              and proof["source_sha256"] == sha and proof["fragment"] == proof["page"] == 4,
              "incorrect early citation")
    plan = cli("plan", "process", "--dry-run", *common)
    full = cli("full", "process", *common)
    cli("final", "status", protocol)
    cli("search", "retrieve", "biblioteka wyspiarska", protocol)
    times["build"] = round(times["structure"] + times["full"], 4)
    result = dict(variant=variant, seconds=times, queue=plan["queue"],
                  stages=[s["action"] for s in full["completed"]], **inspect_run(directory))
    check(not result["missing_values"], f"missing values {result['missing_values']}")
    check(result["early_blocks"][:1] == [38], "early retrieval failed")
    if native:
        check(result["early_ask"] == "ask", "missing early answer task")
        result["early_citation"] = {k: proof[k] for k in ("block", "fragment", "page", "draft")}
        current = cli("sync", "project", "sqlite", protocol)
        check(current["reused"] == 1 and current.get("updated_files", 0) == 0, "incremental sync incomplete")
        result["index"] = {k: current[k] for k in ("documents", "blocks", "sections", "files", "links")}
        check(not list((root / ".genesis").glob("*rag*")), "unexpected retrieval cache")
    else:
        check(result["early_ask"] == "no_current_knowledge", "unexpected baseline for ask")
    print(directory.name, times["build"], "s", flush=True)
    return result


def verify_upgrade(args, output):
    """Upgrade an isolated copy. Keep the v1 run intact for inspection."""
    directory = output / "upgrade"
    original = output / "before-1"
    root = directory / "test"
    shutil.copytree(original, directory)
    env = dict(os.environ, XDG_CONFIG_HOME=str(directory / "config"), XDG_DATA_HOME=str(directory / "data"),
               XDG_CACHE_HOME=str(directory / "cache"), PATH=str(directory / "fixture") + os.pathsep + os.environ["PATH"])
    env.pop("GENESIS_INDEX_ENV", None)

    def cli(*command, raw=False):
        argv = [args.after, *command]
        if not raw:
            argv.append("--flatbuffers")
        proc = subprocess.run(argv, cwd=root, env=env, capture_output=True, timeout=120)
        check(proc.returncode == 0, f"{argv} failed {proc.stderr.decode()[-800:]}")
        return proc.stdout if raw else client.decode(proc.stdout)

    def replay(*commits):
        result = cli("project", "validate", *(arg for c in commits for arg in ("--commit", c)))
        check(result["status"] == "passed" and result["published_views"] == "current"
              and result["files_sha256"] == result["full_files_sha256"]
              and result["unchanged_head"] and not result["differences"], "replay mismatch")
        return result

    source = root / "sources/latarnia"
    extraction = (source / "extraction.json").read_bytes()
    before = replay("HEAD")
    sha = before["full"]["commit"]
    initial = cli("project", "sqlite")
    check(initial["blocks"] == 43 and initial["documents"] == 1, "failed to project old sources")
    check(not (source / "metadata.gfb").exists(), "indexing modified an original record")
    migration = cli("project", "knowledge")
    check(migration["pages"] == 138 and migration["changed"] == ["index.md"]
          and migration["reused"] == 137, "unexpected migration of unrelated pages")
    check("(manifest.gfb)" in (root / "projections/index.md").read_text()
          and (root / "projections/manifest.gfb").exists()
          and not (root / "projections/manifest.json").exists(), "invalid migrated link")
    check(cli("status")["status"] == "ready", "migration invalidated accepted facts")
    cli("project", "markdown", "latarnia")
    mixed = replay(sha, "HEAD")
    check(before["full"]["counts"] == mixed["full"]["counts"]
          and before["full"]["snapshot_sha256"] == mixed["full"]["snapshot_sha256"],
          "changed knowledge while upgrading")
    second = directory / "rev2.pdf"
    second.write_bytes(PDF.read_bytes() + b"\n")
    cli("add", second, "--id", "latarnia")
    diff = cli("diff", "latarnia", "--from", "1", "--to", "2")
    check(diff["from"] == 1 and diff["to"] == 2 and diff["from_commit"] != diff["to_commit"]
          and not diff["patch"], "failed to compare revisions")
    for part in ("metadata", "extraction"):
        old = cli("show", "latarnia", "--revision", "1", "--part", part, raw=True)
        new = cli("show", "latarnia", "--revision", "2", "--part", part, raw=True)
        check(old == (original / f"test/sources/latarnia/{part}.json").read_bytes()
              and new == (source / f"{part}.gfb").read_bytes()
              and not (source / f"{part}.json").exists(), f"incorrect history of {part}")
        if part == "extraction":
            check(json.loads(extraction)["fragments"] == client.decode(new)["fragments"],
                  "source content changed in migration")
    check(not cli("project", "sqlite", "--status")["documents"], "replaced edition still searchable")
    archive = set()
    for path in (root / "projections").rglob("*.md"):
        for target in re.findall(r"\]\(([^()]*knowledge/evidence/[^()]+)\)", path.read_text()):
            check((path.parent / target).is_file(), f"broken archived citation {target}")
            archive.add(Path(target).stem)
    check(len(archive) == 41, "missing historical evidence")
    return {"archived_quotes": len(archive), "git_replay_v1": before["status"], "git_replay_mixed": mixed["status"],
            "views_reused": migration["reused"], "historical_records": "unchanged",
            "replaced_revision_removed_from_search": True}


def main():
    global client
    parser = argparse.ArgumentParser(description=__doc__)
    for variant in ["before", "after", "client"]:
        parser.add_argument("--" + variant, type=lambda s: Path(s).resolve(strict=True), required=True)
    parser.add_argument("--repeat", type=int, default=3)
    parser.add_argument("--out", type=Path, help="new directory for both synthetic workspaces and results")
    args = parser.parse_args()
    sys.path.insert(0, str(args.client))
    import genesis_wire as client
    check(args.repeat >= 1, "specify a positive repeat count")
    if args.out:
        args.out.mkdir(mode=0o700, parents=True)
        output = args.out.resolve()
    else:
        output = Path(tempfile.mkdtemp(prefix="genesis-markdown-"))
    print(output, flush=True)
    runs = []
    for i in range(args.repeat):
        pair = ["before", "after"]
        if i % 2:
            pair.reverse()
        for version in pair:
            runs.append(run(args, version, output / f"{version}-{i+1}"))
        a, b = runs[-2:]
        for field in ("semantic_sha256", "text_sha256", "blocks", "sections", "layout_items", "counts", "events", "links",
                      "verified_quotes", "values_found", "projection_pages"):
            check(a[field] == b[field], f"replay produced different {field}: {a[field]} vs {b[field]}")
    medians = {v: statistics.median(r["seconds"]["build"] for r in runs if r["variant"] == v)
               for v in ("before", "after")}
    summary = {"offline": True, "schema": "grants", "median_seconds": medians,
               "upgrade": verify_upgrade(args, output), "runs": runs}
    (output / "result.json").write_text(json.dumps(summary, indent=2, ensure_ascii=False) + "\n")
    print("Median build time (s)", medians)


if __name__ == "__main__":
    main()
