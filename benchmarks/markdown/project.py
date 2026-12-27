#!/usr/bin/env python3
"""Measure a local SQLite rebuild and no-change refreshes on an isolated copy of GRIEG-v2."""
import argparse
import csv
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
from time import perf_counter_ns

from grieg import check, records

METRICS = ['documents', 'sections', 'blocks', 'files', 'headings', 'links',
           'built', 'reused', 'updated_files', 'removed_files']


def measure(args, decode, env, out):
    writer = csv.DictWriter(out, fieldnames=['scope', 'operation', 'round', 'seconds', 'bytes', *METRICS],
                            lineterminator='\n')
    writer.writeheader()
    for scope, root in [('sources', args.sources), ('full', args.full)]:
        blocks, signature = records(root, decode)
        db = root / '.genesis' / 'markdown.sqlite'
        for i in range(args.refreshes + 1):
            cmd = [args.binary, 'project', 'sqlite', '--flatbuffers']
            if i == 0:
                cmd.append('--rebuild')
            begin = perf_counter_ns()
            response = subprocess.check_output(cmd, cwd=root, env=env, timeout=600)
            seconds = (perf_counter_ns() - begin) / 1e9
            status = decode(response)
            check(status['source_set_sha256'] == signature and status['blocks'] == len(blocks)
                  and status['documents'] == 39 and status['sections'] == 518, 'incomplete index')
            if i == 0:
                check(status['built'] == 39 and status['files'] == status['updated_files'], 'incomplete rebuild')
            else:
                check(status['reused'] == 39 and not any(status[k] for k in ('built', 'updated_files', 'removed_files')),
                      'expected a no-change sync')
            writer.writerow(dict(scope=scope, operation='refresh' if i else 'rebuild',
                                 round=i, seconds=round(seconds, 5), bytes=db.stat().st_size,
                                 **{k: status[k] for k in METRICS}))
            out.flush()
            print(scope, i, f'{seconds:.3f}s', status['files'], 'pages', flush=True)
        conn = sqlite3.connect(db.as_uri() + '?mode=ro', uri=True)
        try:
            check(not conn.execute('PRAGMA foreign_key_check').fetchall(), 'foreign key error')
            check(conn.execute('PRAGMA quick_check').fetchall() == [('ok',)], 'failed SQLite integrity check')
        finally:
            conn.close()


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('sources', 'full', 'binary', 'client', 'out'):
        parser.add_argument(key, type=Path)
    parser.add_argument('--refreshes', type=int, default=5)
    opts = parser.parse_args()
    opts.binary = opts.binary.resolve(strict=True)
    opts.sources = opts.sources.resolve(strict=True)
    opts.full = opts.full.resolve(strict=True)
    check(opts.refreshes > 0 and opts.sources != opts.full, 'use two distinct copies and at least one refresh')
    sys.path.insert(0, str(opts.client.resolve(strict=True)))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as tmp, opts.out.open('x', newline='') as stream:
        env = dict(os.environ, XDG_CONFIG_HOME=tmp, XDG_DATA_HOME=tmp, XDG_CACHE_HOME=tmp)
        measure(opts, decode, env, stream)
