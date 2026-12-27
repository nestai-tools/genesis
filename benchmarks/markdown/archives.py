#!/usr/bin/env python3
"""Isolate the cost of the source records and the response protocol, without invoking AI."""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import random
import re
import shutil
import subprocess
import sys
import tempfile
from time import perf_counter_ns

from grieg import CASES, FIELDS, check, evaluate, records, summarize


def checked(root, path):
    f = (root / path).resolve(strict=True)
    check(f.is_relative_to(root) and f.is_file(), f'invalid input {path}')
    return f


def create_pair(args, env, tmp, decode):
    """Make two new workspaces. Never modify, register or run a command in the input project."""
    converter = tmp / 'fixture'
    subprocess.run(['go', 'build', '-buildvcs=false', '-o', converter, './benchmarks/markdown/fixture'],
                   cwd=Path(__file__).resolve().parents[2], check=True)

    def convert(raw):
        return subprocess.check_output([converter], input=raw, timeout=30)

    def cli(root, *command):
        return subprocess.check_output([args.binary, *command, '--flatbuffers'], cwd=root, env=env, timeout=180)

    old, new = tmp / 'json', tmp / 'flatbuffers'
    for root in (old, new):
        root.mkdir()
        subprocess.run(['git', 'init', '-q'], cwd=root, env=env, check=True)
        subprocess.run([args.binary, 'init', '.', '--name', 'archive-' + root.name],
                       cwd=root, env=env, check=True, stdout=subprocess.DEVNULL)
    original = args.root
    ids = sorted(p.name for p in (original / 'sources').iterdir() if re.fullmatch('SRC-[a-f0-9]{12}', p.name))
    check(len(ids) == 39, 'expected GRIEG-v2 with legacy source records')
    for doc in ids:
        src = Path('sources') / doc
        projection = Path('projection-inputs/enhanced-document') / doc / 'r1'
        rendered = Path('documents') / doc
        for root in (old, new):
            (root / src).mkdir()
            (root / projection).mkdir(parents=True)
        meta = json.loads(checked(original, src / 'metadata.json').read_bytes())
        rev = meta['revision']
        check(meta['id'] == doc and rev['number'] == 1 and rev['extraction'] == str(src / 'extraction.json'),
              'unexpected revision')
        raw = checked(original, src / 'extraction.json').read_bytes()
        source = checked(original, rev['original'])
        check(Path(rev['original']).parent == src and hashlib.sha256(source.read_bytes()).hexdigest() == rev['sha256'],
              'invalid original')
        for path in (Path(rev['original']), src / 'content.md'):
            for root in (old, new):
                shutil.copyfile(checked(original, path), root / path)
        for path in (src / 'metadata.json', src / 'extraction.json', projection / 'structure.json'):
            shutil.copyfile(checked(original, path), old / path)
        st = json.loads((old / projection / 'structure.json').read_bytes())
        check(st['run']['extraction_sha256'] == hashlib.sha256(raw).hexdigest(), 'extraction digest')
        (old / rendered / 'sections').mkdir(parents=True)
        for name in ['index.md', 'content.md', 'manifest.json', 'validation.json', *(
                f'sections/{i:04d}.md' for i in range(1, len(st['sections']) + 1))]:
            shutil.copyfile(checked(original, rendered / name), old / rendered / name)
        native = convert(raw)
        rev['extraction'] = str(src / 'extraction.gfb')
        st['run']['extraction_sha256'] = hashlib.sha256(native).hexdigest()
        (new / src / 'extraction.gfb').write_bytes(native)
        (new / src / 'metadata.gfb').write_bytes(convert(json.dumps(meta).encode()))
        (new / projection / 'structure.gfb').write_bytes(convert(json.dumps(st).encode()))
    # Keep the new manifests and checksums under the control of the real renderer.
    for doc in ids:
        cli(new, 'project', 'markdown', doc)
    for root in (old, new):
        cli(root, 'project', 'sqlite', '--rebuild')
    canonical = records(old, decode)
    check(records(new, decode) == canonical, 'changed text, section paths or source signature')
    return canonical


def compare(args, decode, tmp, output):
    env = dict(os.environ, XDG_CONFIG_HOME=str(tmp), XDG_DATA_HOME=str(tmp), XDG_CACHE_HOME=str(tmp))
    blocks, signature = create_pair(args, env, tmp, decode)
    print(f'validated {len(blocks)} equal blocks', flush=True)
    writer = csv.DictWriter(output, fieldnames=['archive', *FIELDS], lineterminator='\n')
    writer.writeheader()
    rng = random.Random(14)
    commands = {
        'retrieve': ['retrieve', '--limit', '5', '--markdown'],
        'ask': ['ask', '--prepare', '--language', 'pl', '--expect-sources', signature, '--markdown'],
    }
    encodings = ('json', 'flatbuffers')
    for repeat in range(1, args.rounds + 1):
        order = list(enumerate(CASES, 1))
        rng.shuffle(order)
        for number, case in order:
            runs = [(archive, action, mode) for archive in encodings for action in commands for mode in encodings]
            rng.shuffle(runs)
            reference, addresses = {}, {}
            for archive, action, mode in runs:
                cmd = [args.binary, *commands[action], '--' + mode, '--', case['q']]
                start = perf_counter_ns()
                raw = subprocess.check_output(cmd, cwd=tmp / archive, env=env, timeout=120)
                middle = perf_counter_ns()
                value = decode(raw) if mode == 'flatbuffers' else json.loads(raw)
                finish = perf_counter_ns()
                key = (archive, action)
                check(value == reference.setdefault(key, value), f'protocol mismatch {number} {action}')
                found, complete, empty = evaluate(action, value, case, blocks)
                check(found == addresses.setdefault(action, found), f'archive mismatch {number} {action}')
                writer.writerow(dict(archive=archive, round=repeat, question=number, action=action, protocol=mode,
                                     cli_ms=round((middle-start)/1e6, 4), decode_ms=round((finish-middle)/1e6, 4),
                                     total_ms=round((finish-start)/1e6, 4), bytes=len(raw), results=len(found),
                                     complete=complete, negative_empty=empty))
            output.flush()
        print(f'completed round {repeat}/{args.rounds}', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('root', 'binary', 'client', 'out'):
        parser.add_argument(key, type=Path)
    parser.add_argument('--rounds', type=int, default=5)
    opts = parser.parse_args()
    opts.binary = opts.binary.resolve(strict=True)
    opts.root = opts.root.resolve(strict=True)
    check(opts.rounds > 0, 'at least one round required')
    sys.path.insert(0, str(opts.client.resolve(strict=True)))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as tmp, opts.out.open('x', newline='') as stream:
        compare(opts, decode, Path(tmp), stream)
    with opts.out.open() as stream:
        rows = list(csv.DictReader(stream))
    for archive in ('json', 'flatbuffers'):
        print('archive', archive)
        summarize([r for r in rows if r['archive'] == archive])
