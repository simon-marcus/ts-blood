"""Compares ts-blood with type checkers of other makers: others.py REPO after projects.py, others.py summary at the end.

They follow other versions of TypeScript and word some errors differently, so this compares file, line, column and code
of the errors with those of Go's tsc and reports differences, where bench.py wants the same bytes. The counts of files,
symbols and types from --extendedDiagnostics show that a compiler does the same work. Bun doesn't print them.
"""
import hashlib
import io
import json
import os
import platform
import re
import subprocess
import sys
import tarfile
import urllib.request
from statistics import geometric_mean, median

from bench import COMPILERS, RUNS, invoke
from projects import CONFIGS, OUT

NPM = "https://registry.npmjs.org"
# name: (url, sha256, program in the archive)
DOWNLOADS = {
    "ts-rust": ("https://github.com/pingdotgg/ts-rust/releases/download/v0.9.0/tsc-rs-0.9.0-linux-x64.tar.gz",
                "43f18df89e826595ae7acdbb7e21f414534bf3f575a3bbcec90b244399db390d", "tsc-rs-0.9.0-linux-x64/tsc"),
    "bun": (f"{NPM}/@oven/bun-linux-x64/-/bun-linux-x64-1.5.0.tgz",
            "ad27ca7de655a39872dbc6827bb41cd1bdc321eeeacb6d84861d28908784f7b6", "package/bin/bun"),
    "tsrs": (f"{NPM}/@tsrs/linux-x64-gnu/-/linux-x64-gnu-7.1.0.tgz",
             "2a7220791bcd11f39994c5facc3954b4b77f1015f9a8daa4b9148131ac4b45d9", "package/tsrs"),
}
FAST = ("ts-rust", "tsrs")  # these have --fast: more threads that share one store of types
ERROR = re.compile(r"^(?:(.+?)\((\d+),(\d+)\): )?error (TS\d+)", re.MULTILINE)
COUNT = re.compile(r"^(Files|Symbols|Types):\s+(\d+)$", re.MULTILINE)


def install():
    tools = {name: [str(path)] for name, path in COMPILERS.items()}
    for name, (url, checksum, program) in DOWNLOADS.items():
        folder = OUT / "others" / name
        if not folder.exists():
            data = urllib.request.urlopen(url).read()
            if hashlib.sha256(data).hexdigest() != checksum:
                raise ValueError(f"{name}: wrong checksum")
            with tarfile.open(fileobj=io.BytesIO(data)) as archive:
                archive.extractall(folder, filter="data")
        path = folder / program
        path.chmod(0o755)
        tools[name] = [str(path)]
        if name in FAST:
            tools[f"{name} --fast"] = [str(path), "--fast"]
    return tools


def command(name, tool, repo, config):
    flags = ["-p", config, "--noEmit", "--incremental", "false"]
    if repo == "t3code":
        flags += ["--composite", "false"]
    if name == "bun":
        return [tool[0], "check", *flags, "--no-pretty", "--all", "--no-script"]
    return [tool[0], *flags, "--pretty", "false", *tool[1:]]


def errors(answer):
    code, out, err = answer
    return code, sorted(set(ERROR.findall((out + b"\n" + err).decode(errors="replace"))))


def main(repo):
    tools = install()
    results = {}
    for project, config in CONFIGS[repo].items():
        cwd = OUT / repo
        rows = results[project] = {}
        for name, tool in tools.items():
            line = command(name, tool, repo, config)
            answer, _ = invoke(line, cwd)
            row = rows[name] = {"exit": answer[0], "errors": errors(answer)[1], "changed": 0, "samples": []}
            if name != "bun":
                counts, _ = invoke([*line, "--extendedDiagnostics"], cwd)
                row["counts"] = {k: int(v) for k, v in COUNT.findall(counts[1].decode(errors="replace"))}
            if answer[0] not in (0, 1, 2):
                print(project, name, answer[0], answer[1][:300], answer[2][:300], flush=True)
            theirs = rows["tsc-go"]["errors"]
            row["missing"] = [e for e in theirs if e not in row["errors"]]
            row["more"] = [e for e in row["errors"] if e not in theirs]
        names = list(tools)
        for i in range(RUNS):
            turn = i % len(names)
            for name in names[turn:] + names[:turn]:
                answer, usage = invoke(command(name, tools[name], repo, config), cwd)
                rows[name]["samples"].append(usage)
                rows[name]["changed"] += errors(answer) != (rows[name]["exit"], rows[name]["errors"])
        (OUT / f"{repo}.json").write_text(json.dumps(results, indent=1))


def summary():
    rows = {}
    for repo in CONFIGS:
        report = OUT / f"{repo}.json"
        if report.exists():
            rows.update(json.loads(report.read_text()))
    names = list(next(iter(rows.values())))
    of = lambda row, key: median(s[key] for s in row["samples"])
    print(f"{platform.processor()} {os.cpu_count()} cores, median wall seconds of {RUNS} rounds\n")
    print("| Project | " + " | ".join(names) + " |\n|---|" + "---:|" * len(names))
    for project, row in rows.items():
        print(f"| {project} | " + " | ".join(f"{of(row[n], 'wall_s'):.3f}" for n in names) + " |")
    for title, key in (("Times as fast as Go", "wall_s"), ("Go's CPU time / its own", "user_s"), ("Go's memory / its own", "peak_kib")):
        print(f"| **{title}** | " + " | ".join(
            f"{geometric_mean(of(r['tsc-go'], key) / of(r[n], key) for r in rows.values()):.2f}" for n in names) + " |")
    print()
    for project, row in rows.items():
        for n in names:
            r = row[n]
            if r["missing"] or r["more"] or r["changed"]:
                print(f"- {project}, {n}: {len(r['missing'])} errors missing {r['missing'][:3]}, {len(r['more'])} more "
                      f"{r['more'][:3]}, another answer in {r['changed']} rounds")
            if r.get("counts") and r["counts"] != row["tsc-go"]["counts"]:
                print(f"- {project}, {n}: counts {r['counts']}, Go {row['tsc-go']['counts']}")
    (OUT / "others.json").write_text(json.dumps(rows))


if __name__ == "__main__":
    summary() if sys.argv[1] == "summary" else main(sys.argv[1])
