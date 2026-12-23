#!/usr/bin/env python3
"""Compare result files of the Go and Blood module specifier oracles; no tolerance, no skips."""
import json
import sys
from collections import Counter

def load_results(path):
    out = {}
    dups = 0
    lines = 0
    with open(path, 'r', encoding='utf-8') as f:
        for line in f:
            if not line.endswith('\n'):
                raise SystemExit(f'{path}: missing final newline')
            lines += 1
            p = line.rstrip('\n').split('\t')
            if len(p) < 4:
                raise SystemExit(f'{path}:{lines}: short line {line!r}')
            cid, pi, kind, n = int(p[0]), int(p[1]), p[2], int(p[3])
            if len(p) != 4 + n:
                raise SystemExit(f'{path}:{lines}: specifier count mismatch')
            key = (cid, pi)
            if key in out:
                dups += 1
            out[key] = (kind, p[4:])
    return out, dups

def main():
    cases_path, go_path, blood_path = sys.argv[1:4]
    label = sys.argv[4] if len(sys.argv) > 4 else cases_path
    expected = {}
    trees = 0
    with open(cases_path, 'r', encoding='utf-8') as f:
        for line in f:
            if not line.strip():
                continue
            c = json.loads(line)
            trees += 1
            for i, pair in enumerate(c['pairs']):
                expected[(c['id'], i)] = pair
    go, go_dups = load_results(go_path)
    blood, blood_dups = load_results(blood_path)
    compared = 0
    equal = 0
    different = 0
    skipped = 0
    skip_reasons = Counter()
    first_diffs = []
    for key, pair in expected.items():
        g = go.get(key)
        b = blood.get(key)
        if g is None or b is None:
            skipped += 1
            skip_reasons['missing output: ' + ('go' if g is None else '') + (' blood' if b is None else '')] += 1
            continue
        compared += 1
        if g == b:
            equal += 1
        else:
            different += 1
            if len(first_diffs) < 10:
                first_diffs.append((key, pair, g, b))
    extra = (set(go) | set(blood)) - set(expected)
    if extra:
        skipped += len(extra)
        skip_reasons['output for unknown pair'] += len(extra)
    print(f'{label}: trees={trees} expected={len(expected)} compared={compared} equal={equal} different={different} skipped={skipped} go_lines={len(go)} blood_lines={len(blood)} duplicates={go_dups}+{blood_dups}')
    for reason, count in skip_reasons.items():
        print(f'  skipped reason: {reason}: {count}')
    for key, pair, g, b in first_diffs:
        print(f'  DIFF case={key[0]} pair={key[1]} importing={pair.get("importing")} target={pair.get("target")}')
        print(f'    go   ={g}')
        print(f'    blood={b}')
    if different or skipped:
        return 1
    return 0

if __name__ == '__main__':
    raise SystemExit(main())
