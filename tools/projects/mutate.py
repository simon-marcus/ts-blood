#!/usr/bin/env python3
"""Seeded mutations of real projects, checked with Go's tsc and with ours.

mutate.py [NAME ...] [--seed 1] [--files 200] [--batch 40] [--checkers 1,4]

Each project of projects.py is cloned into --work (copy on write, so the checkouts stay as they are). A batch changes that many of its own source files, one to three places each:
  type      another type name of the same file in place of one after `:`, `<`, `|`, `as`, `extends`
  property  a property of an interface or object literal that has a line of its own is deleted
  argument  the last argument of a call is dropped
  chain     `?.` becomes `.`
Files where a change is a syntax error are put back, since syntax errors hide all others. The whole output and the exit code have to be the same. A batch that differs is halved until few files are left, and these are kept with both outputs in --work/found.
"""
import argparse
import difflib
import json
import random
import re
import shutil
import subprocess
import sys
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import projects

TOKEN = re.compile(r"""//[^\n]*|/\*.*?\*/|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`|[A-Za-z_$][\w$]*|\d[\w.]*|\?\.|=>|\s+|.""", re.S)
PROPERTY = re.compile(r"^[ \t]+(?:readonly )?[A-Za-z_$][\w$]*\??: [^\n{}()\[\]`]*[;,]\n", re.M)
WORDS = {"as", "extends", "implements", "keyof"}


def tokens(text):
    return [(m.start(), m.group()) for m in TOKEN.finditer(text) if not m.group().isspace() and not m.group().startswith(("//", "/*"))]


def types(text, toks):
    names = sorted({t for _, t in toks if re.fullmatch(r"[A-Z][a-z]\w+", t)})
    out = []
    for i in range(1, len(toks) - 1):
        at, name = toks[i]
        if name in names and (toks[i - 1][1] in (":", "<", "|", "&") or toks[i - 1][1] in WORDS) and toks[i + 1][1] not in ("(", ".", "="):
            out.append((at, at + len(name), names))
    return out


def arguments(text, toks):
    out, stack = [], []
    for i, (at, t) in enumerate(toks):
        if t in "([{" and len(t) == 1:
            call = t == "(" and i > 0 and re.fullmatch(r"[A-Za-z_$][\w$]*", toks[i - 1][1]) and toks[i - 1][1] not in ("if", "for", "while", "switch", "catch", "function", "return", "typeof", "await", "in", "of", "constructor") and (i < 2 or toks[i - 2][1] in (".", "=", "(", ",", "return", "await", ";", "=>", "?."))
            stack.append([t, call, []])
        elif t in ")]}" and len(t) == 1 and stack:
            kind, call, commas = stack.pop()
            following = toks[i + 1][1] if i + 1 < len(toks) else ""
            if t == ")" and call and commas and following not in ("{", ":", "=>"):
                out.append((commas[-1], at))
        elif t == "," and stack:
            stack[-1][2].append(at)
    return out


def mutate(text, rng):
    toks = tokens(text)
    found = {
        "type": types(text, toks),
        "property": [m.span() for m in PROPERTY.finditer(text)],
        "argument": arguments(text, toks),
        "chain": [(at, at + 2) for at, t in toks if t == "?."],
    }
    kinds = [k for k, v in found.items() if v]
    edits = []
    for _ in range(rng.randint(1, 3)):
        if not kinds:
            break
        kind = rng.choice(kinds)
        item = rng.choice(found[kind])
        start, end = item[:2]
        if any(start < e and s < end for s, e, _, _ in edits):
            continue
        if kind == "type":
            others = [n for n in item[2] if n != text[start:end]]
            if not others:
                continue
            new = rng.choice(others)
        elif kind == "chain":
            new = "" if text[end:end + 1] in ("(", "[") else "."
        else:
            new = ""
        edits.append((start, end, new, kind))
    for start, end, new, _ in sorted(edits, reverse=True):
        text = text[:start] + new + text[end:]
    return text, [e[3] for e in edits]


class Project:
    def __init__(self, name, args):
        self.name, self.args = name, args
        folder, self.config, self.options = projects.PROJECTS[name]
        top = Path(folder).parts[0]
        self.top = args.work / top
        if not self.top.exists():
            args.work.mkdir(parents=True, exist_ok=True)
            subprocess.run(["cp", "-cR", str(projects.BASE / top), str(self.top)], check=True)
        self.folder = args.work / folder
        listed = subprocess.run([str(args.go), "-p", self.config, "--listFilesOnly", *self.options], cwd=self.folder, capture_output=True, text=True).stdout
        own = str(self.top.resolve()) + "/"
        self.files = sorted(f for f in listed.splitlines() if f.startswith(own) and "/node_modules/" not in f and f.endswith((".ts", ".tsx")) and not f.endswith(".d.ts"))

    def check(self, program, checkers):
        return projects.Result(program, (self.folder, self.config, self.options), ["--checkers", str(checkers)])

    def write(self, changes):
        for path, (_, new) in changes.items():
            Path(path).write_bytes(new)

    def restore(self, changes):
        for path, (old, _) in changes.items():
            Path(path).write_bytes(old)

    def syntax_errors(self, changes):
        """The files to put back because their errors hide all others. A type error added on purpose shows whether the types were checked."""
        path = sorted(changes)[0]
        Path(path).write_bytes(changes[path][1] + b"\nexport const probe__: string = 1;\n")
        out = self.check(self.args.go, 4).out.decode("utf-8", "replace")
        if "error TS2322: Type 'number' is not assignable to type 'string'." in out and "probe__" not in out:
            line = changes[path][1].count(b"\n") + 2
            if re.search(rf"^\S*{re.escape(Path(path).name)}\({line},14\): error TS2322", out, re.M):
                return set()
        broken = {str((self.folder / f).resolve()) for f in re.findall(r"^(\S[^\n(]*)\(\d+,\d+\): error TS", out, re.M)} & set(changes)
        assert broken, "nothing was checked, and no changed file has an error:\n" + out[:2000]
        return broken

    def differs(self, changes, checkers):
        self.write(changes)
        try:
            go, blood = self.check(self.args.go, checkers), self.check(self.args.blood, checkers)
            if go.out == blood.out and go.code == blood.code:
                return None
            again = self.check(self.args.go, checkers)
            if again.out != go.out:
                return ("unstable", go, blood)
            return ("different", go, blood)
        finally:
            self.restore(changes)

    def reduce(self, changes, checkers, result):
        items = sorted(changes.items())
        size = len(items)
        while size > 1:
            size = (size + 1) // 2
            for i in range(0, len(items), size):
                part = dict(items[i:i + size])
                if len(part) == len(items):
                    continue
                found = self.differs(part, checkers)
                if found and found[0] == "different":
                    items, result = sorted(part.items()), found
                    break
            else:
                break
        return dict(items), result


def show(project, changes, checkers, result, args, number):
    _, go, blood = result
    out = args.work / "found" / f"{project.name}-{args.seed}-{number}"
    out.mkdir(parents=True, exist_ok=True)
    (out / "go.txt").write_bytes(go.out)
    (out / "blood.txt").write_bytes(blood.out + blood.err[-4000:])
    where = {}
    with open(out / "change.diff", "w") as f:
        for path, (old, new) in changes.items():
            name = str(Path(path).relative_to(project.top.resolve()))
            where[name] = path
            f.writelines(difflib.unified_diff(old.decode().splitlines(True), new.decode().splitlines(True), name, name, n=1))
    (out / "info.json").write_text(json.dumps({"project": project.name, "checkers": checkers, "files": list(where)}))
    print(f"  {len(changes)} files in {out}")
    lines = difflib.unified_diff(go.out.decode("utf-8", "replace").splitlines(), blood.out.decode("utf-8", "replace").splitlines(), "go", "blood", lineterm="", n=0)
    for line in list(lines)[2:10]:
        print("    " + line[:300])
    if blood.err:
        print("    " + blood.err.decode("utf-8", "replace").strip()[:600].replace("\n", "\n    "))


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("names", nargs="*")
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--files", type=int, default=200, help="mutated files per project")
    parser.add_argument("--batch", type=int, default=40)
    parser.add_argument("--checkers", type=lambda s: [int(x) for x in s.split(",")], default=[1, 4])
    parser.add_argument("--go", type=Path, default=projects.GO)
    parser.add_argument("--blood", type=Path, default=projects.BLOOD)
    parser.add_argument("--work", type=Path, default=projects.ROOT / "out/projects-run/mutated")
    args = parser.parse_args()
    args.go, args.blood, args.work = args.go.resolve(), args.blood.resolve(), args.work.resolve()
    total = errors = bad = 0
    for name in args.names or projects.PROJECTS:
        project = Project(name, args)
        rng = random.Random(f"{args.seed}/{name}")
        files = project.files[:]
        rng.shuffle(files)
        done = lines = wrong = number = 0
        while done < args.files and files:
            changes, kinds = {}, {}
            while files and len(changes) < args.batch:
                path = files.pop()
                old = Path(path).read_bytes()
                try:
                    text = old.decode()
                except UnicodeDecodeError:
                    continue
                new, made = mutate(text, rng)
                if new != text:
                    changes[path], kinds[path] = (old, new.encode()), made
            while changes:
                project.write(changes)
                try:
                    broken = project.syntax_errors(changes)
                finally:
                    project.restore(changes)
                if not broken:
                    break
                changes = {k: v for k, v in changes.items() if k not in broken}
            if not changes:
                continue
            done += len(changes)
            number += 1
            for checkers in args.checkers:
                result = project.differs(changes, checkers)
                if not result:
                    continue
                print(f"{name} batch {number} checkers={checkers} {result[0]}", flush=True)
                if result[0] == "different":
                    wrong += 1
                    few, result = project.reduce(changes, checkers, result)
                    show(project, few, checkers, result, args, number)
                    break
            project.write(changes)
            try:
                lines += project.check(args.go, 4).out.count(b"error TS")
            finally:
                project.restore(changes)
        print(f"{name:20} {done} files mutated, {lines} errors in Go, {number} batches, {wrong} different", flush=True)
        total, errors, bad = total + done, errors + lines, bad + wrong
    print(f"total {total} files mutated, {errors} errors in Go, {bad} batches different")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
