#!/usr/bin/env python3
"""Measure a fresh Genesis CLI and the actual Grantoza decoder. No model calls."""
import argparse
import csv
import hashlib
import json
import math
import os
from pathlib import Path
import random
import re
import statistics
import subprocess
import sys
import tempfile
from time import perf_counter_ns

CASES = json.loads(Path(__file__).with_name('grieg.json').read_bytes())
HEADING = re.compile(r'^### Blok (\d+) · fragment [^\n]+\n\n    ', re.M)
FIELDS = ['round', 'question', 'action', 'protocol', 'cli_ms', 'decode_ms', 'total_ms',
          'bytes', 'results', 'complete', 'negative_empty']


def check(ok, error):
    if not ok:
        raise ValueError(error)


def records(root, reader):
    """Check all numbered Markdown blocks against the extraction, outside timed calls."""
    def record(stem):
        native = stem.with_suffix('.gfb')
        if native.exists():
            raw = native.read_bytes()
            return reader(raw), raw
        raw = stem.with_suffix('.json').read_bytes()
        return json.loads(raw), raw

    blocks = {}
    docs = sorted(d for d in (root / 'documents').iterdir() if d.name.startswith('SRC-'))
    signature = hashlib.sha256()
    sections = 0
    for doc in docs:
        source = root / 'sources' / doc.name
        meta, _ = record(source / 'metadata')
        signature.update(f"{doc.name}\t{meta['revision']['sha256']}\n".encode())
        manifest, _ = record(doc / 'manifest')
        extracted, data = record(source / 'extraction')
        check(hashlib.sha256(data).hexdigest() == manifest['run']['extraction_sha256'], 'stale extraction')
        fragments = [f['text'].encode() for f in extracted['fragments']]
        for i, sec in enumerate(manifest['sections'], 1):
            sections += 1
            path = doc / 'sections' / f'{i:04d}.md'
            raw = path.read_bytes().decode('utf-8')
            headings = list(HEADING.finditer(raw))
            check(len(headings) == sec['last'] - sec['first'] + 1 and raw.endswith('\n\n'), 'section coverage')
            for j, h in enumerate(headings):
                n = sec['first'] + j
                end = headings[j + 1].start() if j + 1 < len(headings) else len(raw)
                text = raw[h.end():end - 2].replace('\n    ', '\n')
                b = manifest['blocks'][n - 1]
                key = doc.name, n
                check(b['id'] == n == int(h[1]) and key not in blocks, 'invalid block address')
                check(text == fragments[b['fragment'] - 1][b['start_byte']:b['end_byte']].decode(),
                      'source quotation differs from the original extraction')
                blocks[key] = text, path.relative_to(root).as_posix(), meta['revision']['number']
    check((len(docs), sections, len(blocks), len(CASES)) == (39, 518, 10843, 20), 'expected GRIEG-v2')
    for case in CASES:
        for group in case['evidence']:
            for prefix, nums in group.items():
                names = [doc.name for doc in docs if doc.name.startswith('SRC-' + prefix)]
                check(len(names) == 1 and all((names[0], n) in blocks for n in nums), 'invalid evidence key')
    return blocks, signature.hexdigest()


def evaluate(action, value, case, blocks):
    if action in ('rg', 'sqlite'):
        return value['matches'], '', ''
    if action == 'ask':
        task = value.get('task')
        rows = json.loads(task['prompt'].split('\nInput JSON\n', 1)[1])['sources'] if task else []
        check(len(rows) == value.get('included_blocks', 0), 'packet length')
    else:
        rows = value['hits']
        check(len(rows) <= 5, 'top five exceeded')
    keys = []
    for row in rows:
        key = row['document_id'], row['block']
        text, path, revision = blocks[key]
        check(text == row['text'], 'quotation mismatch')
        if action == 'retrieve':
            check((row['path'], row['revision']) == (path, revision), 'incorrect citation address')
        keys.append(key)
    if not case['evidence']:
        return keys, '', int(not keys)
    complete = all(any(doc.startswith('SRC-' + prefix) and n in nums
                       for prefix, nums in group.items() for doc, n in keys) for group in case['evidence'])
    return keys, int(complete), ''


def trial(args, decode, env, output):
    blocks, signature = records(args.root, decode)
    rng = random.Random(14)
    writer = csv.DictWriter(output, fieldnames=FIELDS, lineterminator='\n')
    writer.writeheader()
    for repeat in range(1, args.rounds + 1):
        order = list(enumerate(CASES, 1))
        rng.shuffle(order)
        for number, case in order:
            commands = {
                'rg': ['rg', '--engine', 'rg', '--limit', '50'],
                'sqlite': ['rg', '--engine', 'sqlite', '--limit', '50'],
                'retrieve': ['retrieve', '--limit', '5', '--markdown'],
                'ask': ['ask', '--prepare', '--language', 'pl', '--expect-sources', signature, '--markdown'],
            }
            runs = [(name, mode) for name in commands for mode in ('json', 'flatbuffers')]
            rng.shuffle(runs)
            reference = {}
            for action, mode in runs:
                literal = action in ('rg', 'sqlite')
                query = case['phrase'] if literal else case['q']
                cmd = [args.binary, *commands[action], '--' + mode, '--', query]
                start = perf_counter_ns()
                raw = subprocess.check_output(cmd, cwd=args.root, env=env, timeout=120)
                middle = perf_counter_ns()
                value = decode(raw) if mode == 'flatbuffers' else json.loads(raw)
                finish = perf_counter_ns()
                check(value == reference.setdefault(action, value), f'protocol mismatch {number} {action}')
                found, complete, empty = evaluate(action, value, case, blocks)
                if literal:
                    check(value['engine'] == action, f'wrong search engine {action}')
                    check(found == reference.setdefault('lines', found), f'literal mismatch {number}')
                writer.writerow(dict(round=repeat, question=number, action=action, protocol=mode,
                                     cli_ms=round((middle-start)/1e6, 4), decode_ms=round((finish-middle)/1e6, 4),
                                     total_ms=round((finish-start)/1e6, 4), bytes=len(raw), results=len(found),
                                     complete=complete, negative_empty=empty))
            output.flush()
        print(f'completed round {repeat}/{args.rounds}', flush=True)


def summarize(rows):
    for action in ('rg', 'sqlite', 'retrieve', 'ask'):
        for mode in ('json', 'flatbuffers'):
            group = [r for r in rows if (r['action'], r['protocol']) == (action, mode)]
            times = sorted(float(r['total_ms']) for r in group)
            if not group:
                continue
            def median(field):
                return statistics.median(float(r[field]) for r in group)
            print(action, mode, f'n={len(times)} median={statistics.median(times):.2f} ms',
                  f'p95={times[math.ceil(0.95 * len(times)) - 1]:.2f} ms',
                  f'decode={median("decode_ms"):.4f} ms median_bytes={median("bytes"):.0f}',
                  *(f'{key}={sum(r[key]=="1" for r in group)}/{sum(bool(r[key]) for r in group)}'
                    for key in ('complete', 'negative_empty') if any(r[key] for r in group)))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', type=Path, help='isolated indexed GRIEG-v2 workspace')
    parser.add_argument('binary', type=Path)
    parser.add_argument('client', type=Path, help='Grantoza skills/grants/scripts directory')
    parser.add_argument('out', type=Path)
    parser.add_argument('--rounds', type=int, default=5)
    opts = parser.parse_args()
    opts.binary = opts.binary.resolve(strict=True)
    opts.root = opts.root.resolve(strict=True)
    check(opts.rounds > 0, 'at least one round required')
    sys.path.insert(0, str(opts.client.resolve(strict=True)))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as tmp, opts.out.open('x', newline='') as stream:
        env = dict(os.environ, XDG_CONFIG_HOME=tmp, XDG_DATA_HOME=tmp, XDG_CACHE_HOME=tmp)
        trial(opts, decode, env, stream)
    with opts.out.open() as stream:
        summarize(list(csv.DictReader(stream)))
