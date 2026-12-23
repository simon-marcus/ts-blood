#!/usr/bin/env python3
"""Compare a full program on installed projects, including reference binding."""
from pathlib import Path
import argparse
import os
import re
import statistics
import subprocess

parser = argparse.ArgumentParser()
parser.add_argument('configs', type=Path, nargs='*')
parser.add_argument('--find', type=Path)
parser.add_argument('--runs', type=int, default=5)
parser.add_argument('--out', type=Path, default=Path('out/program'))
parser.add_argument('--harness', type=Path, default=Path('out/program/harness'))
args = parser.parse_args()
if args.find:
    for config in sorted(args.find.expanduser().glob('*/tsconfig.json')):
        if (config.parent / 'node_modules').is_dir():
            print(config)
    raise SystemExit
if not args.configs or args.runs < 1:
    parser.error('provide a tsconfig and a positive run count')

def go_ms(config, n):
    proc = subprocess.run(['.ref/bin/tsc-go', '-p', config, '--noCheck', '--noEmit',
                           '--incremental', 'false', '--extendedDiagnostics'],
                          text=True, capture_output=True, env={**os.environ, 'GOMAXPROCS': str(n)})
    # tsc reports diagnostics with exit status 1 or 2, even after a complete bind.
    times = dict(re.findall(r'^(\w+) time:\s+([\d.]+)s', proc.stdout, re.M))
    if proc.returncode not in (0, 1, 2) or not ('Program' in times or {'Parse', 'Bind'} <= times.keys()):
        raise RuntimeError(f'tsc exited {proc.returncode} for {config}\n{proc.stdout}{proc.stderr}')
    return 1000 * (float(times['Program']) if 'Program' in times else
                   float(times['Parse']) + float(times['Bind']))

different = 0
compared = 0
args.out.mkdir(parents=True, exist_ok=True)
for index, config in enumerate(args.configs):
    # Worktrees link out/ from another checkout. Use the same spelling as realpath
    # so a linked dependency and a root cannot enter the program twice.
    config = config.expanduser().resolve(strict=True)
    prefix = args.out / f'project-{index}'
    print(config, subprocess.check_output(['out/program/oracle', 'project', config, prefix],
                                          text=True).strip(), flush=True)
    for n in (1, os.cpu_count()):
        go, blood, freeze = [], [], []
        for _ in range(args.runs):
            proc = subprocess.run([args.harness, 'project', prefix], text=True,
                                  capture_output=True, env={**os.environ, 'BLOOD_THREADS':str(n)})
            if 'compared=1' not in proc.stdout:
                raise RuntimeError(proc.stdout + proc.stderr)
            compared += 1
            if proc.returncode:
                print(proc.stdout.strip())
                different += 1
            freeze.append(int(re.search(r'freeze_us=(\d+)',proc.stdout)[1])/1000)
            blood.append(int(re.search(r'program_us=(\d+)',proc.stdout)[1])/1000)
            go.append(go_ms(config, n))
        print(f'{n} threads median ms  Go {statistics.median(go):.1f}  Blood {statistics.median(blood):.1f}  including freeze {statistics.median(freeze):.1f}', flush=True)
print(f'project compared={compared} equal={compared-different} different={different} skipped=0')
raise SystemExit(bool(different))
