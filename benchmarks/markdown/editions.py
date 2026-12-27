#!/usr/bin/env python3
"""Compare literal search on the Markdown of the same original files in two editions."""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import random
import shutil
import subprocess
import sys
import tempfile
from time import perf_counter_ns

from grieg import CASES, FIELDS, check, summarize

LIMIT = 1000


def documents(root, edition):
    paths = {}
    for entry in json.loads((root / 'documents.json').read_bytes())['dokumenty']:
        sha = entry['sha256']
        source = (root / entry['plik']).resolve(strict=True)
        check(source.is_relative_to(root) and hashlib.sha256(source.read_bytes()).hexdigest() == sha,
              'original does not match the inventory')
        doc = entry['id']
        md = (root / '01-sources' / 'text' / (doc + '.md') if edition == 'v1'
              else root / 'documents' / doc / 'content.md').resolve(strict=True)
        check(md.is_relative_to(root) and md.is_file() and sha not in paths, 'missing or duplicate source')
        paths[sha] = md
    return paths


def project(args, env, root, paths):
    def run(*cmd):
        subprocess.run([args.binary, *cmd], check=True, cwd=root, env=env, timeout=120,
                       stdout=subprocess.DEVNULL)
    root.mkdir()
    run('init', '.', '--name', f'GRIEG literal {root.name}')
    (root / 'notes').mkdir(exist_ok=True)
    for sha, path in paths.items():
        shutil.copyfile(path, root / 'notes' / (sha + '.md'))
    run('project', 'sqlite', '--flatbuffers')


def compare(args, decode, tmp, output):
    paths = {e: documents(getattr(args, e).resolve(strict=True), e) for e in ('v1', 'v2')}
    check(len(paths['v1']) == 39 and paths['v1'].keys() == paths['v2'].keys(), 'different originals')
    env = dict(os.environ, XDG_CONFIG_HOME=str(tmp), XDG_DATA_HOME=str(tmp), XDG_CACHE_HOME=str(tmp))
    for edition, files in paths.items():
        project(args, env, tmp / edition, files)
    rng = random.Random(14)
    writer = csv.DictWriter(output, fieldnames=['edition', *FIELDS, 'documents', 'same_documents'],
                            lineterminator='\n')
    writer.writeheader()
    for repeat in range(1, args.rounds + 1):
        order = list(enumerate(CASES, 1))
        rng.shuffle(order)
        for number, case in order:
            runs = [(e, engine, mode) for e in paths for engine in ('rg', 'sqlite')
                    for mode in ('json', 'flatbuffers')]
            rng.shuffle(runs)
            reference, docs, rows = {}, {}, []
            for edition, engine, mode in runs:
                cmd = [args.binary, 'rg', '--engine', engine, '--limit', str(LIMIT), '--' + mode,
                       '--', case['phrase']]
                start = perf_counter_ns()
                raw = subprocess.check_output(cmd, cwd=tmp / edition, env=env, timeout=120)
                middle = perf_counter_ns()
                value = decode(raw) if mode == 'flatbuffers' else json.loads(raw)
                finish = perf_counter_ns()
                found = value['matches']
                check(value['engine'] == engine and len(found) < LIMIT, 'engine mismatch or truncated output')
                check(found == reference.setdefault(edition, found), f'literal mismatch {edition} {number}')
                docs[edition] = {m['path'] for m in found}
                rows.append(dict(edition=edition, round=repeat, question=number, action=engine, protocol=mode,
                                 cli_ms=round((middle-start)/1e6, 4), decode_ms=round((finish-middle)/1e6, 4),
                                 total_ms=round((finish-start)/1e6, 4), bytes=len(raw), results=len(found),
                                 documents=len(docs[edition])))
            for row in rows:
                writer.writerow(dict(row, same_documents=int(docs['v1'] == docs['v2'])))
            output.flush()
        print(f'completed round {repeat}/{args.rounds}', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('v1', 'v2', 'binary', 'client', 'out'):
        parser.add_argument(key, type=Path)
    parser.add_argument('--rounds', type=int, default=5)
    opts = parser.parse_args()
    opts.binary = opts.binary.resolve(strict=True)
    check(opts.rounds > 0, 'at least one round required')
    sys.path.insert(0, str(opts.client.resolve(strict=True)))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as tmp, opts.out.open('x', newline='') as stream:
        compare(opts, decode, Path(tmp), stream)
    with opts.out.open() as stream:
        rows = list(csv.DictReader(stream))
    for edition in ('v1', 'v2'):
        print(edition)
        summarize([r for r in rows if r['edition'] == edition])
    print('different sets of files', sorted({int(r['question']) for r in rows if r['same_documents'] == '0'}))
