#!/usr/bin/env python3
"""against.py BLOOD.txt GO.txt [-n N] [--runs R]: the functions of the checker that take the most instructions beyond Go's.
The files are what `report.py --inclusive -n 3000` prints for the same project with one checker, over R runs each.

A function counts with all that it calls, Go's with its allocations. Names are matched without case and underscores.
A function that Go's compiler inlines has no frame, so a ratio above 9 is left out: it says nothing."""
import argparse, re
a = argparse.ArgumentParser()
a.add_argument("blood"); a.add_argument("go")
a.add_argument("-n", type=int, default=60)
a.add_argument("--runs", type=int, default=1)
o = a.parse_args()

def read(path):
    rows = {}
    for line in open(path):
        m = re.match(r"\s*[\d.]+ %\s+([\d.]+) Mcyc\s+([\d.]+) Minst\s+IPC\s+[\d.]+\s+(\d+)\s+(.*)", line)
        if m: rows.setdefault(m[4].strip(), (float(m[1]) / o.runs, float(m[2]) / o.runs, int(m[3])))
    return rows

def key(name):
    return re.sub(r"[^a-z0-9]", "", re.sub(r"_[0-9a-f]{20,}.*$", "", name).split(".")[-1].lower())

go = {}
for name, v in read(o.go).items():
    if "internal/checker." in name and v[1] > go.get(key(name), (0, 0))[1]: go[key(name)] = v
rows = []
for name, v in read(o.blood).items():
    if not name.startswith("check."): continue
    k = key(name)
    if k.startswith("relater"): k = k[len("relater"):]
    # Go's `f` is often a small function around `fEx` or `fWorker`, and then inlined.
    found = [go[x] for x in (k, re.sub("ex$", "", k), k + "ex", k + "worker") if x in go]
    if found:
        w = max(found, key=lambda x: x[1])
        rows.append((v[1] - w[1], v[1] / max(w[1], 1), v[0] / max(w[0], 1), v, w, name))
print(" more Minst  ratio  of cycles    Blood       Go  samples")
for more, inst, cyc, v, w, name in sorted(rows, reverse=True):
    if inst > 9: continue
    print(f"{more:11.0f} {inst:6.2f} {cyc:10.2f} {v[1]:8.0f} {w[1]:8.0f} {w[2]:8}  {name}")
    o.n -= 1
    if o.n == 0: break
