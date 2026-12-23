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
args = parser.parse_args()
if args.find:
    for config in sorted(args.find.expanduser().glob('*/tsconfig.json')):
        if (config.parent / 'node_modules').is_dir():
            print(config)
    raise SystemExit
if not args.configs or args.runs < 1:
    parser.error('provide a tsconfig and a positive run count')

def run(cmd, **env):
    return subprocess.check_output(cmd, text=True, env={**os.environ, **env})

different = 0
compared = 0
for index, config in enumerate(args.configs):
    prefix = f'out/program/project-{index}'
    print(config, run(['out/program/oracle', 'project', config, prefix]).strip(), flush=True)
    for n in (1, os.cpu_count()):
        go, blood, freeze = [], [], []
        for _ in range(args.runs):
            proc = subprocess.run(['out/program/harness', 'project', prefix], text=True,
                                  capture_output=True, env={**os.environ, 'BLOOD_THREADS':str(n)})
            if 'compared=1' not in proc.stdout:
                raise RuntimeError(proc.stdout + proc.stderr)
            compared += 1
            if proc.returncode:
                print(proc.stdout.strip())
                different += 1
            freeze.append(int(re.search(r'freeze_us=(\d+)',proc.stdout)[1])/1000)
            blood.append(int(re.search(r'program_us=(\d+)',proc.stdout)[1])/1000)
            result = run(['.ref/bin/tsc-go','-p',config,'--noCheck','--noEmit','--incremental','false',
                          '--extendedDiagnostics'], GOMAXPROCS=str(n))
            times = dict(re.findall(r'^(\w+) time:\s+([\d.]+)s', result, re.M))
            go.append(1000*(float(times['Program']) if 'Program' in times else
                            float(times['Parse']) + float(times['Bind'])))
        print(f'{n} threads median ms  Go {statistics.median(go):.1f}  Blood {statistics.median(blood):.1f}  including freeze {statistics.median(freeze):.1f}', flush=True)
print(f'project compared={compared} equal={compared-different} different={different} skipped=0')
raise SystemExit(bool(different))
