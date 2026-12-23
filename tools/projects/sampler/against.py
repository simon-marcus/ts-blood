#!/usr/bin/env python3
"""against.py BINARY SAMPLES GO_TOP [--limit 60]

Seconds of each function in our samples (sampler.c, 1 ms each unless --us) and in Go's profile of the same run.
GO_TOP is the text of `go tool pprof -top -cum -nodecount=100000` for the file that `tsc-go --pprofDir` writes.
Methods of Checker and Relater, and names in snake case or camel case, are taken as the same.
"""
import argparse
import re
import subprocess
import sys
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("binary")
parser.add_argument("samples")
parser.add_argument("go", type=Path)
parser.add_argument("--us", type=float, default=1000)
parser.add_argument("--limit", type=int, default=60)
parser.add_argument("--own", action="store_true", help="order by own instead of inclusive seconds")
args = parser.parse_args()


def plain(name):
    name = re.sub(r"\$[0-9a-f]{20,}$", "", name)
    name = re.sub(r"_[0-9a-f]{12,}$", "", name).split(".")[-1]
    return re.sub(r"^(relater|resolver|nb)_", "", name).replace("_", "").lower()


unit = {"ms": 1e-3, "s": 1, "us": 1e-6, "mins": 60, "": 1}
go = {}
for line in args.go.read_text().splitlines():
    m = re.match(r"\s*([\d.]+)(\w*)\s+[\d.]+%\s+[\d.]+%\s+([\d.]+)(\w*)\s+[\d.]+%\s+(\S+)", line)
    if m and "func" not in m[5].split(".")[-1]:
        key = plain(re.sub(r"\[.*\]", "", m[5]))
        old = go.get(key, (0, 0))
        go[key] = (old[0] + float(m[1]) * unit[m[2]], max(old[1], float(m[3]) * unit[m[4]]))
report = subprocess.run([sys.executable, str(Path(__file__).with_name("report.py")), args.binary, args.samples, "--limit", "100000"], capture_output=True, text=True, check=True).stdout
count = int(report.split()[0])
rows = []
for line in report.splitlines():
    m = re.match(r"\s*([\d.]+)%  incl\s+([\d.]+)%  (\S+)", line)
    if m:
        own, total = (float(x) / 100 * count * args.us / 1e6 for x in (m[1], m[2]))
        rows.append((m[3], own, total, *go.get(plain(m[3]), (None, None))))
key = 1 if args.own else 2
rows.sort(key=lambda r: (r[key + 2] or 0) - r[key])
print("   ours: own  incl |   Go: own  incl")
for name, own, total, a, b in rows[:args.limit]:
    theirs = f"{a:8.2f} {b:5.2f}" if b is not None else "       -     -"
    print(f"{own:11.2f} {total:5.2f} | {theirs}  {re.sub(r'[$][0-9a-f]{20,}$', '', name)}")
