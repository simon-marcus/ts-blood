#!/usr/bin/env python3
"""Reports a file written by sampler.c. See README.md."""
import argparse, bisect, collections, re, struct, subprocess

a = argparse.ArgumentParser()
a.add_argument("binary")
a.add_argument("profile", nargs="+", help="several runs are added up")
a.add_argument("-n", type=int, default=40, help="rows")
a.add_argument("--inclusive", action="store_true", help="a function counts with all that it calls")
a.add_argument("--under", metavar="REGEX", help="only samples with such a function on the stack")
a.add_argument("--asm", metavar="REGEX", help="the instructions of a function with the cycles of the samples at them")
a.add_argument("--system", action="store_true", help="system libraries by function and by the first frames of the program")
a.add_argument("--callers", metavar="REGEX", help="who calls it: cycles of samples by the caller of the outermost match")
a.add_argument("--groups", metavar="FILE", help="lines of NAME<tab>REGEX: a sample belongs to the first name whose regex matches its innermost frame that matches any")
a.add_argument("--threads", action="store_true", help="cycles per thread")
a.add_argument("--critical", metavar="REGEX", help="cycles below such a function per thread: the sum, the largest, the mean of the threads that did a tenth of the largest")
a.add_argument("--ticks", metavar="A:B", help="only samples of these ticks of the sampler, as --timeline prints them")
a.add_argument("--timeline", type=int, metavar="N", help="N slices of time, with the threads that ran")
a.add_argument("--phases", metavar="FILE", help="lines of NAME<tab>REGEX: a sample belongs to the first name found on its stack")
args = a.parse_args()

names, starts = [], []
for line in subprocess.run(["nm", "-n", args.binary], capture_output=True, text=True).stdout.splitlines():
    p = line.split(" ", 2)
    if len(p) == 3 and p[1] in "tT" and p[0]:
        starts.append(int(p[0], 16)); names.append(p[2])
VM = 0x100000000

def clean(s):
    s = re.sub(r"\.cold\.\d+$", "", s)
    s = re.sub(r"^_blood\$[^_]*_", "", s)
    return re.sub(r"\$[0-9a-f]{32}$", "", s)

end = starts[-1] + (1 << 16)
cache = {}
def symbol(pc, call):
    key = (pc - base, call)
    if key not in cache:
        x = pc - base + VM - (1 if call else 0)
        cache[key] = clean(names[bisect.bisect_right(starts, x) - 1]) if starts[0] <= x < end else "(system)"
    return cache[key]

samples = []
for run, path in enumerate(args.profile):
    data = open(path, "rb").read()
    magic, base = struct.unpack_from("<QQ", data)
    assert magic == 0x31464F5250524854, "not a profile"
    at = 16
    while at + 48 <= len(data):
        h, tid, cyc, ins, user, system = struct.unpack_from("<6Q", data, at)
        depth, tick = h & 0xFFFFFFFF, h >> 32
        if at + 48 + 8 * depth > len(data): break
        pcs = struct.unpack_from("<%dQ" % depth, data, at + 48)
        at += 48 + 8 * depth
        stack = [symbol(pcs[0], False)]
        # The link register is the caller only while the function has no frame yet. Else it is the last call's return.
        lr = symbol(pcs[1], True)
        if lr != "(system)" and lr != stack[0] and (depth < 3 or symbol(pcs[2], True) != lr) and stack[0] == "(system)": stack.append(lr)
        stack += [symbol(x, True) for x in pcs[2:]]
        samples.append((tick, tid, cyc, ins, user, system, stack, pcs[0] - base + VM))

if args.ticks:
    lo, hi = map(int, args.ticks.split(":"))
    samples = [s for s in samples if lo <= s[0] < hi]
if args.under:
    r = re.compile(args.under)
    samples = [s for s in samples if any(r.search(f) for f in s[6])]
cyc = sum(s[2] for s in samples) or 1
ins = sum(s[3] for s in samples)
user, system = sum(s[4] for s in samples), sum(s[5] for s in samples)
print(f"{len(samples)} samples, {cyc/1e9:.3f} G cycles, {ins/1e9:.3f} G instructions, IPC {ins/cyc:.2f}, system {100*system/max(1,user+system):.1f} % of time")

def show(rows):
    for name, (c, i, n) in sorted(rows.items(), key=lambda x: -x[1][0])[:args.n]:
        print(f"{100*c/cyc:6.2f} %  {c/1e6:9.1f} Mcyc  {i/1e6:9.1f} Minst  IPC {i/max(1,c):4.2f}  {n:6}  {name}")

def rows_by(key):
    rows = collections.defaultdict(lambda: [0, 0, 0])
    for s in samples:
        for k in key(s):
            r = rows[k]; r[0] += s[2]; r[1] += s[3]; r[2] += 1
    return rows

def table(path):
    return [(n, re.compile(r)) for n, r in (l.rstrip("\n").split("\t", 1) for l in open(path) if "\t" in l)]

if args.asm:
    r, at_pc = re.compile(args.asm), collections.Counter()
    for s in samples:
        if r.search(s[6][0]): at_pc[s[7]] += s[2]
    if at_pc:
        lo, hi = min(at_pc), max(at_pc)
        first = starts[bisect.bisect_right(starts, lo) - 1]
        dis = subprocess.run(["objdump", "-d", "--no-show-raw-insn", f"--start-address={first}", f"--stop-address={hi+64}", args.binary], capture_output=True, text=True).stdout
        for line in dis.splitlines():
            m = re.match(r"([0-9a-f]+):", line)
            c = at_pc.get(int(m.group(1), 16), 0) if m else 0
            print(f"{c/1e6:8.1f}  {line}" if c else f"          {line}")
elif args.system:
    def key(s):
        if s[6][0] != "(system)": return []
        own = [f for f in s[6] if f != "(system)"][:2]
        return [" < ".join(own)]
    show(rows_by(key))
elif args.callers:
    r = re.compile(args.callers)
    def caller(s):
        for i in range(len(s[6]) - 1, -1, -1):
            if r.search(s[6][i]): return [s[6][i + 1] if i + 1 < len(s[6]) else "(root)"]
        return []
    show(rows_by(caller))
elif args.phases:
    t = table(args.phases)
    show(rows_by(lambda s: [next((n for n, r in t if any(r.search(f) for f in s[6])), "(other)")]))
elif args.groups:
    t = table(args.groups)
    show(rows_by(lambda s: [next((n for f in s[6] for n, r in t if r.search(f)), "(other)")]))
elif args.critical:
    r, per = re.compile(args.critical), collections.Counter()
    for s in samples:
        if any(r.search(f) for f in s[6]): per[s[1]] += s[2]
    if not per: raise SystemExit("no sample below such a function. It may be inlined: try its caller")
    top = sorted(per.values(), reverse=True); busy = [c for c in top if c * 10 >= top[0]]
    print(f"sum {sum(top)/1e9:.3f} G, largest {top[0]/1e9:.3f} G, mean of {len(busy)}: {sum(busy)/len(busy)/1e9:.3f} G  " + " ".join(f"{c/1e9:.2f}" for c in busy))
elif args.threads:
    show(rows_by(lambda s: ["thread %d" % s[1]]))
elif args.timeline:
    last = max(s[0] for s in samples) + 1
    width = max(1, last // args.timeline + 1)
    slots = collections.defaultdict(lambda: collections.defaultdict(int))
    for s in samples: slots[s[0] // width][s[1]] += s[2]
    ids = sorted({s[1] for s in samples})
    for k in sorted(slots): print(f"{k*width:7}", " ".join(f"{slots[k].get(i,0)/1e6:7.1f}" for i in ids))
elif args.inclusive:
    show(rows_by(lambda s: set(s[6])))
else:
    show(rows_by(lambda s: [s[6][0]]))
