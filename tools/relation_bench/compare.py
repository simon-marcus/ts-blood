#!/usr/bin/env python3
"""Relations between the types of the test cases of TypeScript, in Blood and in Go.

compare.py [--errors] [--every N] [--from N] [--show N] [--jobs N] [--no-build] [NAME...]

Every case is a program of lib.es5.d.ts and the file. Compared are the ids and flags of the types of its type nodes, all five
relations between them, the numbers of types, symbols, signatures and cached results after that, and with --errors the
messages with their chains and related information. A case where Blood stops at a `todo` is counted apart, by the todo;
what it printed before that is compared too. Everything goes to out/relations/.
"""
import argparse
import collections
import concurrent.futures
import json
import os
import re
import subprocess
import time
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("--errors", action="store_true")
parser.add_argument("--every", type=int, default=10)
parser.add_argument("--from", type=int, default=0, dest="start")
parser.add_argument("--show", type=int, default=5)
parser.add_argument("--jobs", type=int, default=4)
parser.add_argument("--timeout", type=int, default=300, help="seconds without output after which a case counts as hanging (specedNoStackBlown needs 100 in a --dev build, 25 in Go)")
parser.add_argument("--no-build", action="store_true")
parser.add_argument("names", nargs="*")
args = parser.parse_args()

here = Path(__file__).resolve().parent
root = here.parents[1]
os.chdir(root)
out = root / "out/relations" / (os.environ.get("RELATIONS_OUT") or str(os.getpid()) if not args.no_build else os.environ["RELATIONS_OUT"])
out.mkdir(parents=True, exist_ok=True)
go = (root / ".ref/typescript/tsc").resolve()
cases = go / "testdata/tests/cases"
lib = go / "internal/bundled/libs/lib.es5.d.ts"

if not args.no_build:
    (out / "overlay.json").write_text(json.dumps({"Replace": {
        str(go / "internal/checker/zz_relations.go"): str(here / "zz_relations.go"),
        str(go / "zz_relation_bench/main.go"): str(here / "main.go")}}))
    subprocess.run(["go", "build", "-overlay", out / "overlay.json", "-o", out / "go", "./zz_relation_bench"], cwd=go, check=True)
    subprocess.run(["blood", "build", "relation_bench.main", "-o", out / "blood", "--dev"], check=True, stdout=subprocess.DEVNULL)

paths = []
for p in sorted([*(cases / "compiler").rglob("*.ts"), *(cases / "conformance").rglob("*.ts")]):
    text = p.read_bytes()
    if b"@filename" in text.lower() or p.name.endswith(".d.ts") or b" " in bytes(p): continue
    paths.append(p)
if args.names:
    paths = [p for p in paths if p.stem in args.names]
else:
    paths = paths[args.start::args.every]
    # Go needs more than 20 minutes for the messages of this one. Its relations alone take seconds: name it, without --errors.
    if args.errors: paths = [p for p in paths if p.stem != "instantiationCountSharedCheckOrder"]
errors = "errors" if args.errors else "pairs"


def sections(text):
    result = {}
    for part in re.split(r"^@ ", text, flags=re.M)[1:]:
        head, _, body = part.partition("\n")
        result[int(head.split(" ")[0])] = body
    return result


def run(shard):
    mine = paths[shard::args.jobs]
    listing = out / f"files{shard}"
    listing.write_text("".join(f"{p}\n" for p in mine))
    want = sections(subprocess.run([out / "go", lib, listing, errors], capture_output=True, check=True).stdout.decode(errors="replace"))
    got, stopped, at = {}, {}, 0
    while at < len(mine):
        # Watched through files: a case that prints nothing for a while hangs.
        with open(out / f"stdout{shard}", "wb") as o, open(out / f"stderr{shard}", "wb") as e:
            process = subprocess.Popen([out / "blood", lib, listing, errors, str(at)], stdout=o, stderr=e)
        size, since = 0, time.monotonic()
        while (code := process.poll()) is None:
            time.sleep(0.02)
            now = (out / f"stdout{shard}").stat().st_size
            if now != size: size, since = now, time.monotonic()
            elif time.monotonic() - since > args.timeout:
                process.kill()
                process.wait()
                code = -9
                break
        stdout = (out / f"stdout{shard}").read_bytes()
        stderr = f"nothing for {args.timeout} s" if code == -9 else (out / f"stderr{shard}").read_text(errors="replace")
        part = sections(stdout.decode(errors="replace"))
        got.update(part)
        if code == 0: break
        last = max(part, default=at)
        todo = re.search(r"check: .*", stderr)
        stopped[last] = todo.group() if todo else stderr.strip()[:1500] or f"exit {code}"
        at = last + 1
        (out / f"progress{shard}").write_text(f"{at} of {len(mine)}\n")
    return mine, want, got, stopped


STATE = re.compile(r"^((?:collected|related|reported) \d+) (\d+)(.*)$", re.M)


def forgive_suggestions(a, b):
    """Go shares the symbols of the primitive types that it suggests for names between checkers and doesn't count them; Blood
    makes six per checker. So the count of symbols may be six more, and nothing else."""
    wanted = [m.group(2) for m in STATE.finditer(a)]
    def fix(m):
        go_count = wanted.pop(0) if wanted else ""
        return f"{m.group(1)} {go_count}{m.group(3)}" if go_count and int(m.group(2)) - int(go_count) == 6 else m.group()
    return STATE.sub(fix, b)


forgiven = 0
same = compared_pairs = messages = skipped = 0
todos = collections.Counter()
traps, different = [], []
with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
    for mine, want, got, stopped in pool.map(run, range(args.jobs)):
        for i, path in enumerate(mine):
            a, b = want.get(i, ""), got.get(i, "")
            if not a or re.search(r"^(\d+:[ \d]*)?panic ", a, re.M):
                skipped += 1
                continue
            if i in stopped:
                b = b[:b.rfind("\n") + 1]
                a = a[:len(b)]
                if stopped[i].startswith("check: "): todos[stopped[i]] += 1
                else: traps.append((path, stopped[i]))
            if a != b:
                fixed = forgive_suggestions(a, b)
                if fixed == a: forgiven += 1
                b = fixed
            if a != b: different.append((path, a, b))
            elif i not in stopped:
                same += 1
                compared_pairs += sum(5 * l.count(" ") for l in a.splitlines() if re.match(r"\d+:", l))
                messages += len(re.findall(r"^error ", a, flags=re.M))
for name in ("todos", "traps", "different"): (out / name).write_text("")
(out / "todos").write_text("".join(f"{n} {t}\n" for t, n in todos.most_common()))
(out / "traps").write_text("".join(f"{p}\n{t}\n\n" for p, t in traps))
with open(out / "different", "w") as f:
    for n, (path, a, b) in enumerate(different):
        x, y = a.splitlines(), b.splitlines()
        k = next((k for k in range(min(len(x), len(y))) if x[k] != y[k]), min(len(x), len(y)))
        context = next((l for l in reversed(x[:k + 1]) if l.startswith("error ")), "")
        text = f"{path}\n  line {k + 1} {context}\n" + "".join(f"  Go    {l[:400]}\n" for l in x[k:k + 4]) + "".join(f"  Blood {l[:400]}\n" for l in y[k:k + 4])
        f.write(text + "\n")
        if n < args.show: print(text)
print(f"{len(paths)} cases, {skipped} of them left out (syntax errors, or Go panics)")
print(f"{same} complete and the same ({compared_pairs} answers, {messages} failures reported)")
print(f"in {forgiven} cases Blood counts six symbols more, for the primitive types it suggests: forgiven")
print(f"{len(different)} different (some of them up to where Blood stopped)")
print(f"{sum(todos.values())} stopped at a todo:", ", ".join(f"{t.removeprefix('check: ')} {n}" for t, n in todos.most_common(12)))
print(f"{len(traps)} trapped otherwise")
print(out)
