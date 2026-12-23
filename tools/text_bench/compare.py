#!/usr/bin/env python3
"""Texts of the types of the libs or of the test cases of TypeScript, in Blood and in Go.

compare.py [--symbols] [--cases] [--every N] [--from N] [--show N] [--jobs N] [--no-build] [--release] [NAME...]

Without --cases: one program of all bundled libs, once for each of its files. With --cases every case is a program of
lib.es5.d.ts and the file. Compared are the texts of all type nodes (and with --symbols of all declared symbols) in several
sets of flags, and the numbers of types, symbols and signatures after that. Where Blood stops at a `todo` it is counted
apart, by the todo; what it printed before that is compared too. Everything goes to out/texts/.
"""
import argparse
import collections
import concurrent.futures
import json
import os
import re
import subprocess
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("--symbols", action="store_true")
parser.add_argument("--cases", action="store_true")
parser.add_argument("--every", type=int, default=1)
parser.add_argument("--from", type=int, default=0, dest="start")
parser.add_argument("--show", type=int, default=5)
parser.add_argument("--jobs", type=int, default=4)
parser.add_argument("--no-build", action="store_true")
parser.add_argument("--release", action="store_true")
parser.add_argument("names", nargs="*")
args = parser.parse_args()

# text_bench runs on the main thread, tsc on a big one: without this, deep but finite recursion is a trap here only.
# By the shell, since macOS refuses setrlimit for the stack from Python.
BIG_STACK = ["sh", "-c", 'ulimit -s "$(ulimit -Hs)" && exec "$@"', "sh"]

here = Path(__file__).resolve().parent
root = here.parents[1]
os.chdir(root)
out = root / "out/texts" / (os.environ.get("TEXTS_OUT") or str(os.getpid()) if not args.no_build else os.environ["TEXTS_OUT"])
out.mkdir(parents=True, exist_ok=True)
go = (root / ".ref/typescript/tsc").resolve()
cases = go / "testdata/tests/cases"
libs = go / "internal/bundled/libs"

if not args.no_build:
    (out / "overlay.json").write_text(json.dumps({"Replace": {
        str(go / "internal/checker/zz_texts.go"): str(here / "zz_texts.go"),
        str(go / "zz_text_bench/main.go"): str(here / "main.go")}}))
    subprocess.run(["go", "build", "-overlay", out / "overlay.json", "-o", out / "go", "./zz_text_bench"], cwd=go, check=True)
    subprocess.run(["blood", "build", "text_bench.main", "-o", out / "blood", *([] if args.release else ["--dev"])], check=True, stdout=subprocess.DEVNULL)

programs = []
if args.cases:
    for p in sorted([*(cases / "compiler").rglob("*.ts"), *(cases / "conformance").rglob("*.ts")]):
        text = p.read_bytes()
        if b"@filename" in text.lower() or p.name.endswith(".d.ts") or b" " in bytes(p): continue
        programs.append((p.stem, f"1 {libs / 'lib.es5.d.ts'} {p}"))
else:
    files = sorted(libs.glob("lib.*.d.ts"))
    programs = [(p.name, " ".join([str(i), *map(str, files)])) for i, p in enumerate(files)]
programs = [p for p in programs if p[0] in args.names] if args.names else programs[args.start::args.every]
mode = "symbols" if args.symbols else "types"


def sections(text):
    result = {}
    for part in re.split(r"^@ ", text, flags=re.M)[1:]:
        head, _, body = part.partition("\n")
        result[int(head)] = body
    return result


def run(shard):
    mine = programs[shard::args.jobs]
    listing = out / f"files{shard}"
    listing.write_text("".join(f"{p}\n" for _, p in mine))
    if not mine: return mine, {}, {}, {}
    want = sections(subprocess.run([out / "go", listing, mode], capture_output=True, check=True).stdout.decode(errors="replace"))
    got, stopped, at = {}, {}, 0
    while at < len(mine):
        try:
            r = subprocess.run([*BIG_STACK, out / "blood", listing, mode, str(at)], capture_output=True, timeout=1200)
            code, stdout, stderr = r.returncode, r.stdout, r.stderr.decode(errors="replace")
        except subprocess.TimeoutExpired as e:
            code, stdout, stderr = 1, e.stdout or b"", "timeout"
        part = sections(stdout.decode(errors="replace"))
        got.update(part)
        if code == 0: break
        last = max(part, default=at)
        todo = re.search(r"check: .*", stderr)
        stopped[last] = todo.group() if todo else stderr.strip()[:1500] or f"exit {code}"
        at = last + 1
    return mine, want, got, stopped



same = equal_texts = skipped = 0
todos = collections.Counter()
kinds = collections.Counter()
traps, different = [], []
with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
    for mine, want, got, stopped in pool.map(run, range(args.jobs)):
        for i, (name, _) in enumerate(mine):
            a, b = want.get(i, ""), got.get(i, "")
            if not a:
                skipped += 1
                continue
            x, y = a.splitlines(), b.splitlines()
            if x[-1].startswith("panic "):
                skipped += 1
                x.pop()
                n = min(len(x), len(y))
                x, y = x[:n], y[:n]
            elif i in stopped:
                x = x[:len(y)]
                if stopped[i].startswith("check: "): todos[stopped[i]] += 1
                else: traps.append((name, stopped[i]))
            elif x == y: same += 1
            wrong = [k for k in range(max(len(x), len(y))) if k >= len(x) or k >= len(y) or x[k] != y[k]]
            if wrong:
                different.append((name, x, y, wrong))
                kinds.update((x[k][:2] if k < len(x) else "-") for k in wrong)
            equal_texts += sum(k < len(y) and l == y[k] and l.startswith(" ") for k, l in enumerate(x))
for name in ("todos", "traps", "different"): (out / name).write_text("")
(out / "todos").write_text("".join(f"{n} {t}\n" for t, n in todos.most_common()))
(out / "traps").write_text("".join(f"{p}\n{t}\n\n" for p, t in traps))
with open(out / "different", "w") as f:
    for n, (name, x, y, wrong) in enumerate(different):
        text = f"{name}: {len(wrong)} of {len(x)} lines\n"
        for k in wrong[:4]:
            context = next((l for l in reversed(x[:k + 1]) if l[:2] in ("T ", "S ")), "")
            text += f"  line {k + 1}, {context}\n    Go    {x[k][:600] if k < len(x) else '-'}\n    Blood {y[k][:600] if k < len(y) else '-'}\n"
        f.write(text + "\n")
        if n < args.show: print(text)
print(f"{len(programs)} programs, {skipped} of them only in part or not at all (syntax errors, or Go panics)")
print(f"{same} complete and the same; {equal_texts} texts the same")
print(f"{len(different)} different (some of them up to where Blood stopped)", dict(kinds.most_common(8)))
print(f"{sum(todos.values())} stopped at a todo:", ", ".join(f"{t.removeprefix('check: ')} {n}" for t, n in todos.most_common(12)))
print(f"{len(traps)} trapped otherwise")
print(out)
