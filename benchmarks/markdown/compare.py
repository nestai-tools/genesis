#!/usr/bin/env python3
"""Pair queries to a previous Genesis executable and the current Markdown engine.

Uses only pre-existing projections in isolated copies. No init, add, process,
projection build or model request is performed.
"""
import argparse
import csv
import json
import os
from pathlib import Path
import random
import subprocess
import sys
import tempfile
from time import perf_counter_ns

from grieg import CASES, FIELDS, check, evaluate, records


def compare(args, decode, env, stream):
    blocks, signature = records(args.root, decode)
    check((blocks, signature) == records(args.previous_root, decode), 'different source editions')
    rng = random.Random(23)
    writer = csv.DictWriter(stream, fieldnames=['variant', *FIELDS], lineterminator='\n')
    writer.writeheader()
    for repeat in range(1, args.rounds + 1):
        order = list(enumerate(CASES, 1))
        rng.shuffle(order)
        for number, case in order:
            runs = [(command, after) for command in ('retrieve', 'ask') for after in (True, False)]
            rng.shuffle(runs)
            for action, after in runs:
                mode = 'flatbuffers' if after else 'json'
                options = (['--limit', '5'] if action == 'retrieve'
                           else ['--prepare', '--language', 'pl', '--expect-sources', signature])
                cmd = [args.binary if after else args.previous_binary, action,
                       '--markdown' if after else args.previous_search, *options, '--' + mode, '--', case['q']]
                begin = perf_counter_ns()
                raw = subprocess.check_output(cmd, cwd=args.root if after else args.previous_root, env=env, timeout=120)
                middle = perf_counter_ns()
                value = decode(raw) if after else json.loads(raw)
                finish = perf_counter_ns()
                found, complete, empty = evaluate(action, value, case, blocks)
                writer.writerow(dict(variant='sqlite' if after else 'legacy', round=repeat, question=number,
                                     action=action, protocol=mode, cli_ms=round((middle-begin)/1e6, 4),
                                     decode_ms=round((finish-middle)/1e6, 4), total_ms=round((finish-begin)/1e6, 4),
                                     bytes=len(raw), results=len(found), complete=complete, negative_empty=empty))
            stream.flush()
        print(f'completed round {repeat}/{args.rounds}', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('previous_root', 'root', 'previous_binary', 'binary', 'client', 'out'):
        parser.add_argument(key, type=Path)
    parser.add_argument('--previous-search', required=True, help='search option understood by the previous CLI')
    parser.add_argument('--rounds', type=int, default=5)
    opts = parser.parse_args()
    for key in ('previous_root', 'root', 'previous_binary', 'binary', 'client'):
        setattr(opts, key, getattr(opts, key).resolve(strict=True))
    check(opts.root != opts.previous_root and opts.rounds > 0, 'use two isolated copies and a positive round count')
    sys.path.insert(0, str(opts.client))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as tmp, opts.out.open('x', newline='') as stream:
        env = dict(os.environ, XDG_CONFIG_HOME=tmp, XDG_DATA_HOME=tmp, XDG_CACHE_HOME=tmp)
        compare(opts, decode, env, stream)
