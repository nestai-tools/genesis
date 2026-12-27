#!/usr/bin/env python3
"""Check GRIEG-v2 view migration on a disposable, offline copy of a v1 project."""
import argparse
from hashlib import sha256
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile

from grieg import check


def verify(opts, decode, tmp):
    # Only use a local clone of the data directories, never a user's repo,
    # Git configuration, provider settings, service credentials or registry.
    root = tmp / 'work'
    root.mkdir()
    env = dict(PATH=os.environ['PATH'], HOME=str(tmp), XDG_CONFIG_HOME=str(tmp),
               XDG_CACHE_HOME=str(tmp), XDG_DATA_HOME=str(tmp), GOMAXPROCS='6',
               GIT_CONFIG_NOSYSTEM='1', GIT_TERMINAL_PROMPT='0')
    files = ['genesis.init.json', 'sources', 'documents', 'schemas', 'knowledge', 'projections']
    files += [name for name in ('notes', 'projection-inputs') if (opts.root / name).exists()]

    def regular(src, dst):
        check(stat.S_ISREG(os.lstat(src).st_mode), 'expected a regular file')
        return shutil.copyfile(src, dst)

    def visit(directory, entries):
        for entry in entries:
            check(not (Path(directory) / entry).is_symlink(), 'unexpected symlink')
        return {'.git', '.genesis'}

    def git(*args):
        return subprocess.check_output(['git', *args], cwd=root, env=env)

    def cli(*args):
        value = subprocess.check_output([opts.binary, *args, '--flatbuffers'], cwd=root, env=env, timeout=600)
        return decode(value)

    for name in files:
        src = opts.root / name
        check(not src.is_symlink(), 'unexpected project symlink')
        if src.is_dir():
            shutil.copytree(src, root / name, copy_function=regular, ignore=visit)
        else:
            regular(src, root / name)
    previous = root / 'projections/manifest.json'
    check(previous.is_file() and not previous.with_suffix('.gfb').exists(), 'expected an old manifest')
    old = sha256(previous.read_bytes()).digest()
    git('init', '-q')
    git('config', 'gc.auto', '0')
    git('add', '--', *files)
    git('-c', 'user.name=Genesis', '-c', 'user.email=test@example.invalid',
        'commit', '-qm', 'Test original views')
    print('Snapshot created in isolated Git repository.', flush=True)
    state = cli('project', 'sqlite')
    check((state['documents'], state['blocks'], state['files']) == (39, 10843, 46667), 'wrong fixture')
    before = cli('process', '--dry-run', '--language', 'pl')
    check([s['action'] for s in before['steps']] == ['project.knowledge'], 'unexpected pending work')
    print('Checked 39 editions and the pending deterministic step.', flush=True)
    applied = cli('project', 'knowledge')
    check(applied == before['projections'], 'plan and publication differ')
    check(applied['changed'] == ['index.md'] and not applied['removed'] and
          applied['built'] == 1 and applied['reused'] == applied['pages'] - 1, 'unexpected page rebuild')
    changed = set(git('diff', '--name-only', '--no-renames', 'HEAD^', 'HEAD').decode().splitlines())
    check(changed == {'projections/manifest.json', 'projections/manifest.gfb', 'projections/index.md'},
          'source or knowledge changed')
    check(sha256(git('show', 'HEAD^:projections/manifest.json')).digest() == old, 'lost preimage')
    check(not git('status', '--porcelain', '--untracked-files=no'), 'dirty tracked files')
    print('Published', applied['built'], 'page and reused', applied['reused'], flush=True)
    after = cli('process', '--dry-run', '--language', 'pl')
    check(after['status'] == 'ready' and not after.get('pending_steps'), 'migration left pending work')
    check(all(before[k] == after[k] for k in ('counts', 'active_evidence', 'documents')),
          'changed knowledge or source editions')
    sync = cli('project', 'sqlite')
    check(not any(sync[k] for k in ('built', 'updated_files', 'removed_files')), 'incomplete incremental refresh')
    check(all(state[k] == sync[k] for k in ('source_set_sha256', 'documents', 'sections', 'blocks', 'files')),
          'changed Markdown coverage')
    print('Ready.', after['counts'], 'No additional SQLite changes.', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('root', 'binary', 'client'):
        parser.add_argument(key, type=Path)
    opts = parser.parse_args()
    opts.root = opts.root.resolve(strict=True)
    opts.binary = opts.binary.resolve(strict=True)
    sys.path.insert(0, str(opts.client.resolve(strict=True)))
    from genesis_wire import decode
    with tempfile.TemporaryDirectory() as work:
        verify(opts, decode, Path(work))
