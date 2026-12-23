#!/usr/bin/env python3
"""ab.py [-n RUNS] [-C DIR] PROGRAM PROGRAM... -- ARGS: runs the programs in turn and prints the median of instructions,
cycles, wall time, CPU time and memory of each. The counts hold also on a busy machine; wall time doesn't."""
import argparse, re, statistics, subprocess, sys
i = sys.argv.index("--")
a = argparse.ArgumentParser()
a.add_argument("-n", type=int, default=5)
a.add_argument("-C", default=".")
a.add_argument("programs", nargs="+")
o = a.parse_args(sys.argv[1:i])
rows = {p: [] for p in o.programs}
outputs = {}
for _ in range(o.n):
    for p in o.programs:
        r = subprocess.run(["/usr/bin/time", "-l", p, *sys.argv[i + 1:]], cwd=o.C, capture_output=True, text=True)
        def value(name):
            m = re.search(r"([\d.]+)\s+" + name, r.stderr)
            return float(m.group(1)) if m else 0.0
        rows[p].append((value("instructions retired") / 1e9, value("cycles elapsed") / 1e9, value("real"),
                        value("user") + value("sys"), value("maximum resident") / 1e6))
        outputs.setdefault(p, r.stdout)
first = None
for p in o.programs:
    m = [statistics.median(x) for x in zip(*rows[p])]
    low = min(x[1] for x in rows[p])
    first = first or m
    same = "" if outputs[p] == outputs[o.programs[0]] else "  OUTPUT DIFFERS"
    print(f"{m[0]:7.2f} Ginst ({m[0]/first[0]:.3f})  {m[1]:7.2f} Gcyc ({m[1]/first[1]:.3f}, least {low:.2f})  wall {m[2]:.2f} s  cpu {m[3]:.2f} s  {m[4]:.0f} MB  {p.split('/')[-1]}{same}")
