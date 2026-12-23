#!/usr/bin/env python3
"""report.py BINARY SAMPLES [--limit 40] [--callers NAME] [--callees NAME] [--under NAME]

Own and inclusive share of each function, from the file that sampler.c writes. Names come from `nm`.
  --callers NAME  who calls the functions with NAME in their name, up to --depth frames up
  --under NAME    own shares of what runs below them
"""
import argparse
import bisect
import collections
import struct
import subprocess
import re
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("binary")
parser.add_argument("samples", type=Path)
parser.add_argument("--limit", type=int, default=40)
parser.add_argument("--callers")
parser.add_argument("--under")
parser.add_argument("--depth", type=int, default=3)
args = parser.parse_args()
addresses, names = [], []
for line in subprocess.run(["nm", "-n", args.binary], capture_output=True, text=True).stdout.splitlines():
    m = re.match(r"([0-9a-f]+) [tT] (.*)", line)
    if m:
        addresses.append(int(m[1], 16))
        names.append(re.sub(r"#[0-9a-f]{20,}", "", m[2].removeprefix("_")))
data = args.samples.read_bytes()
slide, depth = struct.unpack_from("<QQ", data)
end = addresses[-1] + 0x10000


def name(pc):
    pc -= slide
    if not addresses[0] <= pc < end:
        return "(system)"
    return names[bisect.bisect_right(addresses, pc) - 1]


cache = {}
own, total, callers = collections.Counter(), collections.Counter(), collections.Counter()
count = 0
for at in range(16, len(data), depth * 8):
    row = [x for x in struct.unpack_from(f"<{depth}Q", data, at) if x]
    # The second entry is the link register: a caller only in a leaf without a frame.
    stack = [cache[x] if x in cache else cache.setdefault(x, name(x if i == 0 else x - 4)) for i, x in enumerate(row)]
    if len(stack) > 2 and (stack[1] == stack[2] or stack[1] == stack[0]):
        del stack[1]
    while len(stack) > 1 and stack[0] == "(system)":
        del stack[0]
        stack[0] = stack[0] + " > system" if stack[0] != "(system)" else stack[0]
    if args.under:
        hit = next((i for i, s in enumerate(stack) if args.under in s), None)
        if hit is None:
            continue
        stack = stack[:hit + 1]
    count += 1
    own[stack[0]] += 1
    total.update(set(stack))
    if args.callers:
        hit = next((i for i, s in enumerate(stack) if args.callers in s), None)
        if hit is not None:
            callers[" < ".join(stack[hit:hit + args.depth + 1])] += 1
print(count, "samples")
if args.callers:
    for k, v in callers.most_common(args.limit):
        print(f"{100 * v / count:6.2f}% {k}")
else:
    left, right = own.most_common(args.limit), total.most_common(args.limit * 2)
    print("   own  function")
    for k, v in left:
        print(f"{100 * v / count:6.2f}%  incl {100 * total[k] / count:6.2f}%  {k}")
    print("\n  incl  function")
    for k, v in right:
        print(f"{100 * v / count:6.2f}%  {k}")
