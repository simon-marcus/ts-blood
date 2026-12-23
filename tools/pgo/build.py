"""Builds the release compiler with a profile of itself at work: python3 tools/pgo/build.py [-o out/execute/tsc]

Builds it with counters, lets that compile the projects below, and builds again with what was counted. The profile is
new every time, since a function that changed loses its part of it. It stays in out/pgo/tsc.profdata for other programs
made of the same packages. Needs Blood's Clang with its llvm-profdata, git and npm.

None of the projects may be one that tools/linux/projects.py measures, or a package of the same repository.
"""
import argparse
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools/linux"))
from projects import REPOS, checkout  # noqa: E402

OUT = ROOT / "out/pgo"
RAW = OUT / "raw"
PROFILE = OUT / "tsc.profdata"
TRAINING = {
    # generic types and template literals, tests included
    "hono": ("honojs/hono", "602ee7762c7fe2e1152a64ab963fdd38f190c0a7"),
    # React components
    "primer": ("primer/react", "4dca8fd23d53c4b5686ac9302d999750942f2590"),
    # classes and decorators for Node, ten packages with references; the tests have errors without a test runner's types
    "nest": ("nestjs/nest", "4f555bf9f80a5ca229f84780bdea7d0196f8d514"),
    # JavaScript with types in JSDoc
    "svelte": ("sveltejs/svelte", "2185d00b751f361ddbd42311bad75888785100e1"),
}
CHECK = ["--noEmit", "--incremental", "false", "--composite", "false"]
EMIT = ["--noEmit", "false", "--incremental", "false", "--composite", "false", "--declaration", "--sourceMap",
        "--declarationMap", "--outDir", "{out}"]
# project, arguments. {out} is a new empty directory. The exit code may be 0, 1 or 2: a project may have errors.
RUNS = [
    ("hono", ["-p", "tsconfig.spec.json", *CHECK, "--checkers", "1"]),
    ("hono", ["-p", "tsconfig.spec.json", *CHECK, "--checkers", "4"]),
    ("hono", ["-p", "tsconfig.build.json", *EMIT, "--checkers", "4"]),
    ("primer", ["-p", "packages/react/tsconfig.json", *CHECK, "--checkers", "1"]),
    ("primer", ["-p", "packages/react/tsconfig.json", *CHECK, "--checkers", "4"]),
    ("primer", ["-p", "packages/react/tsconfig.build.json", *EMIT, "--emitDeclarationOnly", "false", "--checkers", "4"]),
    ("nest", ["-p", "tsconfig.spec.json", *CHECK, "--checkers", "1", "--pretty"]),
    ("nest", ["-p", "tsconfig.json", *CHECK, "--checkers", "4"]),
    ("nest", ["-p", "tsconfig.json", *EMIT, "--checkers", "1"]),
    ("nest", ["--build", "packages/tsconfig.json", "--force"]),
    ("nest", ["--build", "packages/tsconfig.json"]),
    ("svelte", ["-p", "packages/svelte/tsconfig.json", *CHECK, "--checkers", "1"]),
    ("svelte", ["-p", "packages/svelte/tsconfig.json", *CHECK, "--checkers", "4"]),
    ("svelte", ["-p", "packages/svelte/tsconfig.json", "--noEmit", "--incremental", "--tsBuildInfoFile", "{out}/info", "--checkers", "4"]),
]


def fail(text):
    sys.exit(f"profile guided build: {text}")


def blood(entry, target, pgo):
    line = ["blood", "build", "--release", "--lto", "thin", "--pgo", pgo, entry, "-o", str(target)]
    done = subprocess.run(line, cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    print(done.stdout, end="", flush=True)
    if done.returncode:
        fail(f"blood ended with {done.returncode}")
    return done.stdout


def tool():
    """The llvm-profdata beside the Clang that Blood runs. One of another version may not read the counters."""
    path = subprocess.run([os.environ.get("BLOOD_CC", "clang"), "-print-prog-name=llvm-profdata"],
                          stdout=subprocess.PIPE, text=True, check=True).stdout.strip()
    if not os.path.isabs(path):
        fail("Clang has no llvm-profdata beside it. On Debian and Ubuntu it is in the package llvm")
    return path


def projects():
    measured = {slug.lower() for slug, _ in REPOS.values()}
    for name, (slug, sha) in TRAINING.items():
        if slug.lower() in measured:
            fail(f"{slug} is measured, so it can't be trained on")
        folder = OUT / "projects" / f"{name}-{sha[:12]}"
        if not folder.exists():
            part = folder.with_suffix(".part")
            shutil.rmtree(part, ignore_errors=True)
            # The lock file decides anyway, and npm's versions disagree about Nest's peer dependencies.
            checkout(part, slug, sha, OUT / "manager", ["--legacy-peer-deps"])
            part.rename(folder)
        yield name, folder


def train(compiler):
    folders = dict(projects())
    env = {"PATH": "/usr/bin:/bin", "HOME": "/nonexistent"}
    if sys.platform != "darwin":
        library = OUT / "exit.so"
        subprocess.run([os.environ.get("BLOOD_CC", "clang"), "-O1", "-shared", "-fPIC", ROOT / "tools/pgo/exit.c",
                        "-o", library], check=True)
        env["LD_PRELOAD"] = str(library)
    shutil.rmtree(RAW, ignore_errors=True)
    RAW.mkdir(parents=True)
    raws = []
    for i, (name, args) in enumerate(RUNS):
        emit = OUT / "emit"
        shutil.rmtree(emit, ignore_errors=True)
        emit.mkdir()
        raw = RAW / f"{i}.profraw"
        env["LLVM_PROFILE_FILE"] = str(raw.with_suffix("")) + ("%c.profraw" if sys.platform == "darwin" else ".profraw")
        line = [str(compiler), *(a.replace("{out}", str(emit)) for a in args)]
        start = time.monotonic()
        done = subprocess.run(line, cwd=folders[name], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=900)
        files = sum(p.is_file() for p in emit.rglob("*"))
        print(f"{name} {' '.join(args)}: exit {done.returncode}, {done.stdout.count(b'error TS')} errors, {files} files, "
              f"{time.monotonic() - start:.1f} s", flush=True)
        if done.returncode not in (0, 1, 2):
            fail(f"the compiler with counters failed: {done.stderr[:500]!r}")
        if "{out}" in " ".join(args) and not files:
            fail("nothing was written")
        if not raw.is_file() or not raw.stat().st_size:
            fail(f"no counters were written: {done.stderr[:500]!r}")
        raws.append(raw)
    return raws


def merge(raws):
    profdata = tool()
    PROFILE.unlink(missing_ok=True)
    subprocess.run([profdata, "merge", "--failure-mode=any", "-o", PROFILE, *raws], check=True)
    text = subprocess.run([profdata, "show", "--value-cutoff=1", PROFILE], stdout=subprocess.PIPE, text=True, check=True).stdout
    print(text, end="", flush=True)
    functions = re.search(r"Total functions: (\d+)", text)
    used = re.search(r"Number of functions with maximum count \(>= 1\): (\d+)", text)
    if not functions or not used or int(used[1]) * 2 < int(functions[1]):
        fail("less than half of the functions ran while training")
    return int(functions[1])


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("-o", dest="target", type=Path, default=ROOT / "out/execute/tsc")
    target = parser.parse_args().target.resolve()
    target.parent.mkdir(parents=True, exist_ok=True)
    OUT.mkdir(parents=True, exist_ok=True)
    counting = OUT / "tsc-counting"
    start = time.monotonic()
    tool()
    blood("tsc.main", counting, "generate")
    built = time.monotonic()
    raws = train(counting)
    functions = merge(raws)
    trained = time.monotonic()
    # Blood always reports how much of the profile it could use.
    said = re.search(r"pgo: (\d+) stale fn\(s\).*?(\d+) live fn\(s\) unprofiled", blood("tsc.main", target, f"use={PROFILE}"))
    if not said:
        target.unlink()
        fail("Blood didn't say whether it used the profile")
    if int(said[1]) or int(said[2]) * 2 > functions:
        target.unlink()
        fail(f"the profile doesn't fit: {said[0]}")
    print(f"built {target}: with counters {built - start:.0f} s, training {trained - built:.0f} s, "
          f"with the profile {time.monotonic() - trained:.0f} s")


if __name__ == "__main__":
    main()
