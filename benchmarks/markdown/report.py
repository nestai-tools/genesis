#!/usr/bin/env python3
"""Check the published benchmark matrices and print their medians. Standard library only."""
import argparse
from contextlib import redirect_stdout
import csv
from collections import defaultdict
from itertools import product
import json
import math
from pathlib import Path
import statistics

from grieg import CASES, check


def group_by(root, name, keys):
    groups = defaultdict(list)
    with (root / name).open() as stream:
        for row in csv.DictReader(stream):
            groups[tuple(row[k] for k in keys)].append(row)
    return groups


def numbers(rows, field):
    return [float(r[field]) for r in rows]


def by_question(root):
    """Render the paired query results using only the public measurements."""
    def samples(name, *keys):
        return group_by(root, name + '.csv', ['question', *keys])

    ranking = samples('ranking', 'action', 'variant')
    full = samples('grieg', 'action', 'protocol')
    archive = samples('archives', 'action', 'archive', 'protocol')
    editions = samples('editions', 'edition')

    def ms(rows):
        return f'{statistics.median(numbers(rows, "total_ms")):.2f}'.replace('.', ',')

    def literal(text):
        return text.replace('|', r'\|').replace('\n', ' ')

    def count(rows, key):
        values = {row[key] for row in rows}
        check(len(values) == 1, f'inconsistent {key} for a question')
        return next(iter(values))

    print('# GRIEG · wyniki dla poszczególnych pytań\n')
    print('W tabelach podano mediany czasu od uruchomienia Genesis do odczytu odpowiedzi w Pythonie, '
          'w milisekundach. Każda komórka dotyczy jednego pytania. Żadna próba nie uruchamia modelu.\n')
    print('## Wyszukiwarka i kompletność źródeł\n')
    print('Kolumny „5” dotyczą pięciu trafień, a „64” materiału do odpowiedzi z maksymalnie 64 bloków. '
          'W nawiasie podano liczbę udanych prób i liczbę powtórzeń. Sukces wymaga co najmniej jednego '
          'bloku z każdej grupy dowodów. Pytania kontrolne 19 i 20 wymagają pustego wyniku.\n')
    print('| Nr | Pytanie | FastRAG 5 | SQLite 5 | FastRAG 64 | SQLite 64 |')
    print('|---:|---|---:|---:|---:|---:|')
    for i, case in enumerate(CASES, 1):
        cells = [str(i), literal(case['q'])]
        for action, variant in product(['retrieve', 'ask'], ['legacy', 'sqlite']):
            rows = ranking[str(i), action, variant]
            passed = sum(r['complete' if case['evidence'] else 'negative_empty'] == '1' for r in rows)
            cells.append(f'{ms(rows)} ({passed}/{len(rows)})')
        print('| ' + ' | '.join(cells) + ' |')
    print('\n## Dosłowna fraza w Markdown\n')
    print('Czas dotyczy całego projektu v2 z limitem 50 trafień i odpowiedzią GNS1. '
          'Trzy ostatnie kolumny pochodzą z oddzielnego porównania samych 39 plików źródłowych '
          'w obu wydaniach, bez obcinania wyników.\n')
    print('| Nr | Fraza | ripgrep | FTS5 | Pliki v1 | Pliki v2 | Ten sam zestaw plików |')
    print('|---:|---|---:|---:|---:|---:|---|')
    for i, case in enumerate(CASES, 1):
        cells = [str(i), literal(case['phrase'])]
        cells += [ms(full[str(i), engine, 'flatbuffers']) for engine in ('rg', 'sqlite')]
        v1, v2 = (editions[str(i), edition] for edition in ('v1', 'v2'))
        cells += [count(v1, 'documents'), count(v2, 'documents'),
                  'Tak' if count(v1 + v2, 'same_documents') == '1' else 'Nie']
        print('| ' + ' | '.join(cells) + ' |')
    print('\n## Format przesyłanej odpowiedzi i format rekordów na dysku\n')
    print('Obie pary dotyczą pięciu trafień z SQLite. Pierwsza zmienia wyłącznie format odpowiedzi '
          'w pełnym projekcie. Druga zmienia wyłącznie format rekordów w dwóch kopiach źródeł, '
          'zawsze przesyłając wynik w GNS1. Czasy porównujemy w obrębie jednej pary.\n')
    print('| Nr | Odpowiedź JSON | Odpowiedź GNS1 | Rekordy JSON | Rekordy GNS1 |')
    print('|---:|---:|---:|---:|---:|')
    for i in map(str, range(1, len(CASES) + 1)):
        modes = ['json', 'flatbuffers']
        cells = [i] + [ms(full[i, 'retrieve', mode]) for mode in modes]
        cells += [ms(archive[i, 'retrieve', mode, 'flatbuffers']) for mode in modes]
        print('| ' + ' | '.join(cells) + ' |')


def compare_sets(root, name, dimension, columns):
    groups = group_by(root, name, dimension)
    check(groups.keys() == set(columns), f'{name} has a missing or unexpected variant')
    rounds = max(int(r['round']) for rows in groups.values() for r in rows)
    trials = set(product(range(1, rounds + 1), range(1, len(CASES) + 1)))
    print(name, '· total p50 / p95, parent decode p50 [ms], response p50 [B], positive, empty')
    literal = {}
    for key, rows in sorted(groups.items()):
        actual = {(int(r['round']), int(r['question'])) for r in rows}
        check(trials == actual and len(rows) == len(actual), f'wrong trials for {key}')
        for r in rows:
            check(all(math.isfinite(float(r[f])) and float(r[f]) >= 0
                      for f in ('cli_ms', 'decode_ms', 'total_ms')), 'invalid timing')
            check(abs(float(r['total_ms']) - float(r['cli_ms']) - float(r['decode_ms'])) < 0.001,
                  'inconsistent CLI and decode time')
            complete = CASES[int(r['question']) - 1]['evidence']
            trials_key = (r.get('edition'), r['round'], r['question'])
            if r['action'] in ('rg', 'sqlite'):
                check(r['results'] == literal.setdefault(trials_key, r['results']), f'literal count {trials_key}')
            elif 'legacy' not in key:
                check(r['complete' if complete else 'negative_empty'] == '1', f'evidence {key}, {trials_key}')
        times = sorted(numbers(rows, 'total_ms'))
        passed = sum(r['complete'] == '1' for r in rows)
        empty = sum(r['negative_empty'] == '1' for r in rows)
        print('  ', '/'.join(key), len(times), round(statistics.median(times), 3),
              round(times[math.ceil(0.95 * len(times)) - 1], 3),
              round(statistics.median(numbers(rows, 'decode_ms')), 4),
              statistics.median(numbers(rows, 'bytes')), passed, empty)
    if name == 'editions.csv':
        changed = sorted({int(r['question']) for rows in groups.values() for r in rows if r['same_documents'] == '0'})
        print('  different files across editions', changed)


def report(root):
    data = json.loads((root / 'pipeline.json').read_text())
    check(data['offline'], 'expected offline replay')
    runs = data['runs']
    check(len(runs) > 0 and len(runs) % 2 == 0, 'unpaired pipeline results')
    for field in ('semantic_sha256', 'text_sha256', 'counts', 'blocks', 'sections', 'layout_items',
                  'projection_pages', 'verified_quotes', 'values_found', 'events', 'links'):
        check(all(run[field] == runs[0][field] for run in runs), f'pipeline drift in {field}')
    for variant in ('before', 'after'):
        times = [r['seconds']['build'] for r in runs if r['variant'] == variant]
        check(len(times) == len(runs) // 2 and statistics.median(times) == data['median_seconds'][variant],
              'wrong pipeline median')
    print('pipeline [s]', data['median_seconds'])
    for key, rows in group_by(root, 'build.csv', ['scope', 'operation']).items():
        print('  ', '/'.join(key), len(rows), 'runs', statistics.median(numbers(rows, 'seconds')), 's')
    modes = ['json', 'flatbuffers']
    actions = ['retrieve', 'ask']
    compare_sets(root, 'ranking.csv', ['variant', 'action'],
                 product(['legacy', 'sqlite'], actions))
    compare_sets(root, 'grieg.csv', ['action', 'protocol'],
                 product(['rg', 'sqlite', *actions], modes))
    compare_sets(root, 'archives.csv', ['archive', 'action', 'protocol'],
                 product(modes, actions, modes))
    compare_sets(root, 'editions.csv', ['edition', 'action', 'protocol'],
                 product(['v1', 'v2'], ['rg', 'sqlite'], modes))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', nargs='?', type=Path, default=Path(__file__).with_name('results'))
    parser.add_argument('--questions', action='store_true', help='print per-question Markdown tables')
    opts = parser.parse_args()
    if opts.questions:
        with redirect_stdout(None):
            report(opts.root)
        by_question(opts.root)
    else:
        report(opts.root)
