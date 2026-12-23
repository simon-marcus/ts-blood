#!/usr/bin/env python3
"""Check real projects with Go's tsc and with ours, and compare stdout and exit code byte for byte.

projects.py list
projects.py run [NAME|DIR|CONFIG ...] [--checkers 1,4] [--diff] [--counts]
projects.py cases [NAME ...]
projects.py times [NAME ...] [--runs N] [--checkers 4]

NAME is a project of PROJECTS below, a checkout in out/projects. Anything else is a path of a
config or of its directory. `cases` runs the small ones in tools/projects/cases, each a difference that was found. `--counts` also compares files, lines, symbols, types and instantiations.
"""
import argparse
import difflib
import os
from pathlib import Path
import re
import statistics
import subprocess
import sys
import threading
import time

ROOT = Path(__file__).resolve().parents[2]
GO = (ROOT / ".ref/bin/tsc-go").resolve()
BLOOD = ROOT / "out/projects-run/tsc"
BASE = (ROOT / "out/projects").resolve()
NO_COMPOSITE = ["--composite", "false"]
# folder in out/projects, config, more options. Smallest first. t3code-pin is the commit that the bench workflow measures.
PROJECTS = {
    "trpc-server": ("trpc", "packages/server/tsconfig.json", []),
    "typeorm": ("typeorm", "packages/typeorm/tsconfig.bench.json", []),
    "t3-shared": ("t3code-pin/packages/shared", "tsconfig.json", NO_COMPOSITE),
    "excalidraw": ("excalidraw", "tsconfig.bench.json", []),
    "playwright": ("playwright", "tsconfig.json", []),
    "t3-desktop": ("t3code-pin/apps/desktop", "tsconfig.json", NO_COMPOSITE),
    "t3-client-runtime": ("t3code-pin/packages/client-runtime", "tsconfig.json", NO_COMPOSITE),
    "trpc": ("trpc", "tsconfig.json", []),
    "t3-mobile": ("t3code-pin/apps/mobile", "tsconfig.json", NO_COMPOSITE),
    "t3-web": ("t3code-pin/apps/web", "tsconfig.json", NO_COMPOSITE),
    "sentry": ("sentry", "tsconfig.json", []),
    "t3-server": ("t3code-pin/apps/server", "tsconfig.json", NO_COMPOSITE),
    "vscode": ("vscode", "src/tsconfig.json", []),
}
COUNT = re.compile(r"^(Files|Lines|Identifiers|Symbols|Types|Instantiations):\s+(\d+)$", re.M)
SPEED = re.compile(r"^(Memory used|Config time|Parse time|Bind time|Check time|Total time):\s+([\d.]+)", re.M)


def resolve(name):
    if name in PROJECTS:
        folder, config, options = PROJECTS[name]
        return BASE / folder, config, options
    path = Path(name).resolve()
    if path.is_dir():
        path /= "tsconfig.json"
    return path.parent, path.name, []


class Result:
    def __init__(self, program, where, more, limit=600, count=False):
        cwd, config, options = where
        command = [str(program), "-p", config, "--noEmit", "--incremental", "false", "--pretty", "false", *options, *more]
        if count:  # macOS: the only way to instruction counts without root
            command = ["/usr/bin/time", "-l", *command]
        start = time.monotonic()
        env = {"PATH": "/usr/bin:/bin", "HOME": "/nonexistent"}
        env.update({k: v for k, v in os.environ.items() if k.startswith("BLOOD_") or k.startswith("GO")})
        proc = subprocess.Popen(command, cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        parts = {}
        err = threading.Thread(target=lambda: parts.__setitem__("err", proc.stderr.read()))
        err.start()
        timer = threading.Timer(limit, proc.kill)
        timer.start()
        self.out = proc.stdout.read()
        err.join()
        _, status, use = os.wait4(proc.pid, 0)
        timer.cancel()
        self.wall = time.monotonic() - start
        proc.returncode = self.code = os.waitstatus_to_exitcode(status)
        self.err = parts["err"]
        self.cpu = use.ru_utime + use.ru_stime
        self.memory = use.ru_maxrss
        text = self.out.decode("utf8", "replace")
        self.counts = dict(COUNT.findall(text))
        found = re.search(rb"(\d+)\s+instructions retired", self.err)
        self.instructions = int(found[1]) if found else 0
        found = re.search(rb"(\d+)\s+maximum resident", self.err)
        if found:
            self.memory = int(found[1])
        self.speed = dict(SPEED.findall(text))


def differs(go, blood):
    """Answers "" if both are equal, or how they differ."""
    if blood.code < 0 or blood.code >= 100:
        lines = blood.err.decode("utf8", "replace").strip().splitlines()
        return f"crash (exit {blood.code}) " + (lines[0][:300] if lines else "")
    if go.out != blood.out:
        a, b = go.out.splitlines(), blood.out.splitlines()
        sa, sb = set(a), set(b)
        minus = sum(x not in sb for x in a)
        plus = sum(x not in sa for x in b)
        return f"different: {minus} lines only in Go, {plus} only in Blood"
    if go.code != blood.code:
        return f"exit code {go.code} in Go, {blood.code} in Blood"
    return ""


def show(go, blood, limit):
    a = go.out.decode("utf8", "replace").splitlines(True)
    b = blood.out.decode("utf8", "replace").splitlines(True)
    sys.stdout.writelines(list(difflib.unified_diff(a, b, "go", "blood", n=1))[:limit])


def run(args):
    failed = 0
    for name in args.names or PROJECTS:
        where = resolve(name)
        for n in args.checkers:
            more = ["--checkers", str(n)]
            go, blood = Result(args.go, where, more), Result(args.blood, where, more)
            answer = differs(go, blood)
            lines = go.out.count(b"\n")
            print(f"{getattr(name, 'name', name):20} checkers={n} {answer or 'equal'} ({lines} lines, {len(re.findall(rb'error TS', go.out))} errors; "
                  f"Go {go.wall:.2f}s, Blood {blood.wall:.2f}s)", flush=True)
            failed += answer != ""
            if answer and args.diff:
                if not answer.startswith("crash"):
                    show(go, blood, args.limit)
                sys.stdout.writelines(blood.err.decode("utf8", "replace").splitlines(True)[1:args.limit])
            if args.counts:
                a = Result(args.go, where, more + ["--extendedDiagnostics"])
                b = Result(args.blood, where, more + ["--extendedDiagnostics"])
                for key, value in a.counts.items():
                    if b.counts.get(key) != value:
                        print(f"    {key}: {value} in Go, {b.counts.get(key)} in Blood", flush=True)
                        failed += 1
    return int(failed > 0)


def times(args):
    for name in args.names or PROJECTS:
        where = resolve(name)
        for n in args.checkers:
            more = ["--checkers", str(n), "--extendedDiagnostics"]
            rows = {"go": [], "blood": []}
            for _ in range(args.runs):
                rows["go"].append(Result(args.go, where, more, count=True))
                rows["blood"].append(Result(args.blood, where, more, count=True))
            def of(who, get):
                return statistics.median(get(r) for r in rows[who])
            texts = []
            for title, get in (("check", lambda r: float(r.speed.get("Check time", 0))), ("total", lambda r: float(r.speed.get("Total time", 0))), ("wall", lambda r: r.wall),
                               ("cpu", lambda r: r.cpu), ("Ginsn", lambda r: r.instructions / 1e9), ("GiB", lambda r: r.memory / 2**30)):
                a, b = of("go", get), of("blood", get)
                texts.append(f"{title} {a:.2f} {b:.2f} {a / b if b else 0:.2f}x")
            print(f"{name:20} checkers={n} " + " | ".join(texts), flush=True)
    print("Go, Blood, Go / Blood. Medians of", args.runs, "runs. Load:", *(f"{x:.1f}" for x in os.getloadavg()))
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("command", choices=("list", "run", "cases", "times"))
    parser.add_argument("names", nargs="*")
    parser.add_argument("--checkers", type=lambda s: [int(x) for x in s.split(",")], default=None)
    parser.add_argument("--diff", action="store_true")
    parser.add_argument("--limit", type=int, default=40, help="lines of a difference")
    parser.add_argument("--counts", action="store_true")
    parser.add_argument("--runs", type=int, default=3)
    parser.add_argument("--go", default=GO)
    parser.add_argument("--blood", default=BLOOD, type=lambda s: Path(s).resolve())
    args = parser.parse_args()
    if args.command == "list":
        for name, (folder, config, options) in PROJECTS.items():
            print(f"{name:20} {folder}/{config}", *options, "" if (BASE / folder).exists() else "(missing)")
        return 0
    if args.checkers is None:
        args.checkers = [4] if args.command == "times" else [1, 4]
    if args.command == "cases":
        folder = Path(__file__).resolve().parent / "cases"
        args.names = [folder / n for n in args.names or sorted(p.name for p in folder.iterdir() if p.is_dir())]
    return times(args) if args.command == "times" else run(args)


if __name__ == "__main__":
    sys.exit(main())
