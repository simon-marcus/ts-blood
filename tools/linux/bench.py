"""Run on Linux after projects.py. Extra compilers: bench.py trpc rust=/path/to/tsc ..."""
import hashlib
import json
import os
from pathlib import Path
import shutil
from statistics import median
import subprocess
import sys
import tempfile
import time

from projects import CONFIGS, OUT, REPOS, ROOT

RUNS = 10
COMPILERS = {"tsc-go": ROOT / ".ref/bin/tsc-go", "ts-blood": ROOT / "out/execute/tsc"}


def invoke(command, cwd):
    # Regular files avoid pipe backpressure and let us wait4 the compiler itself.
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        start = time.perf_counter()
        with subprocess.Popen(command, cwd=cwd, stdout=out, stderr=err) as proc:
            _, status, usage = os.wait4(proc.pid, 0)
            wall = time.perf_counter() - start
            proc.returncode = os.waitstatus_to_exitcode(status)
        out.seek(0)
        err.seek(0)
        return (proc.returncode, out.read(), err.read()), {
            "wall_s": wall, "user_s": usage.ru_utime, "peak_kib": usage.ru_maxrss,
        }


def instructions(command, cwd, expected):
    # Separate run so perf startup and memory are excluded from timed samples.
    with tempfile.NamedTemporaryFile() as f:
        answer, _ = invoke(["perf", "stat", "-x,", "-e", "instructions:u", "-o", f.name,
                            "--", *command], cwd)
        if answer != expected:
            raise ValueError("output changed under perf")
        return int(f.read().split(b",")[0])


def benchmark(repo, config, result, perf):
    cwd = OUT / repo
    flags = ["-p", config, "--noEmit", "--incremental", "false", "--pretty", "false"]
    if repo == "t3code":
        flags.extend(["--composite", "false"])
    result["flags"] = flags
    if not (cwd / config).is_file():
        raise FileNotFoundError(config)
    samples = result["samples"] = {key: [] for key in COMPILERS}
    result["warmup"] = {}
    names = list(COMPILERS)
    for round_no in range(RUNS + 1):
        offset = round_no % len(names)
        for name in names[offset:] + names[:offset]:
            answer, usage = invoke([COMPILERS[name], *flags], cwd)
            code, stdout, stderr = answer
            if round_no == 0:
                result["warmup"][name] = {"exit": code, "stdout_bytes": len(stdout),
                    "sha256": hashlib.sha256(stdout).hexdigest()}
                if name == "tsc-go":
                    expected = answer
                    if code not in (0, 1, 2) or stderr or (code and b"error TS" not in stdout):
                        raise ValueError(f"Go failed ({code}) {stderr[:200]!r}")
            if answer != expected:
                pos = next((i for i, (x, y) in enumerate(zip(stdout, expected[1])) if x != y),
                           min(len(stdout), len(expected[1])))
                print(f"{name} vs Go at stdout byte {pos}: {stdout[pos:pos+200]!r} vs "
                      f"{expected[1][pos:pos+200]!r}, stderr {stderr[:200]!r}", flush=True)
                raise ValueError(f"{name} differs in round {round_no} (exit {code}/{expected[0]})")
            if round_no:
                samples[name].append(usage)
    result["instructions"] = {
        k: instructions([v, *flags], cwd, expected) if perf else None for k, v in COMPILERS.items()}


def main(repo):
    perf = bool(shutil.which("perf") and subprocess.run(
        ["perf", "stat", "-e", "instructions:u", "true"], capture_output=True).returncode == 0)
    results = {}
    for project, config in CONFIGS[repo].items():
        print(project, flush=True)
        row = results[project] = {"source": REPOS[repo], "commit": os.getenv("GITHUB_SHA")}
        try:
            benchmark(repo, config, row, perf)
        except (ValueError, OSError) as exc:
            row["error"] = str(exc)
            print(exc, flush=True)
        (OUT / f"{repo}.json").write_text(json.dumps(results, indent=2))
    return int(any("error" in r for r in results.values()))


def summary():
    rows = {}
    print("| Project | Compiler | Exit | Median wall s | Median user s | Peak MiB | Instructions |")
    print("|---|---|---:|---:|---:|---:|---:|")
    for repo, configs in CONFIGS.items():
        report = OUT / f"{repo}.json"
        data = json.loads(report.read_text()) if report.exists() else {}
        for project in configs:
            row = rows[project] = data.get(project, {"error": "missing result"})
            if "error" in row:
                print(f"| {project} | {row['error']} | — | — | — | — | — |")
                continue
            for name, runs in row["samples"].items():
                wall = median(r["wall_s"] for r in runs)
                user = median(r["user_s"] for r in runs)
                peak = max(r["peak_kib"] for r in runs) / 1024
                print(f"| {project} | {name} | {row['warmup'][name]['exit']} | {wall:.3f} | "
                      f"{user:.3f} | {peak:.1f} | {row['instructions'][name] or '—'} |")
    (OUT / "bench.json").write_text(json.dumps(rows, indent=2))
    return int(any("error" in r for r in rows.values()))


if __name__ == "__main__":
    if sys.argv[1] == "summary":
        sys.exit(summary())
    for arg in sys.argv[2:]:
        key, value = arg.split("=", 1)
        if not key or key in COMPILERS:
            raise ValueError(key)
        COMPILERS[key] = Path(value).resolve(strict=True)
    sys.exit(main(sys.argv[1]))
