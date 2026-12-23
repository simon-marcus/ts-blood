"""Runs TypeScript's own test cases through the command line of a finished compiler and of Go's, and compares the exit
code, both output streams and every file written: python3 tools/pgo/cases.py out/execute/tsc [--every N] [-j N]

The baselines go through a worker of their own (tools/checkcases), so they say little about the program that is published.
Each case is written to disk with the options it asks for, the first value where it lists several.
"""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
CASES = ROOT / ".ref/typescript/tsc/testdata/tests/cases"
GO = ROOT / ".ref/bin/tsc-go"
DIRECTIVE = re.compile(rb"^//\s*@(\w+)\s*:\s*([^\r\n]*)")
# For Go's test program, not for tsc.
HARNESS = {"allownontsextensions", "baselinefile", "checkorder", "currentdirectory", "filename", "fullemitpaths", "includebuiltfile",
           "libfiles", "link", "noerrortruncation", "noimplicitreferences", "notypesandsymbols", "runexternalcode", "suppressoutputpathcheck",
           "symlink", "traceresolution", "typescriptversion", "usecasesensitivefilenames", "contentmapper"}
# Differ in every build, not only in one with a profile. To be corrected.
KNOWN = {"compiler/contentMapperModuleFormat.ts", "compiler/contentMapperProjectReferenceSharedExtension.ts",
         "compiler/contentMapperProjectReferenceUnbuiltOutput.ts", "compiler/defaultRootDirInheritedInclude.ts",
         "compiler/pathsValidation1.ts", "conformance/typings/typingsLookup3.ts"}
SOURCE = (".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs")


def read(path):
    """The files and options of a case. A path that leads out of the folder has no place on a real disk."""
    options, files, name, lines = {}, {}, path.name, []
    for line in path.read_bytes().removeprefix(b"\xef\xbb\xbf").splitlines(True):
        found = DIRECTIVE.match(line)
        if not found:
            lines.append(line)
        elif found[1].lower() == b"filename":
            if any(x.strip() for x in lines):
                files[name] = b"".join(lines)
            name, lines = found[2].decode("utf8", "replace").strip(), []
        else:
            options[found[1].decode().lower()] = found[2].decode("utf8", "replace").split(",")[0].strip().rstrip(";")
            if found[1].lower() in (b"lib", b"types", b"typeroots"):
                options[found[1].decode().lower()] = found[2].decode("utf8", "replace").strip().replace(" ", "")
    files[name] = b"".join(lines)
    clean = {}
    for name, text in files.items():
        name = PurePosixPath(re.sub(r"^[A-Za-z]:", "", name.replace("\\", "/")).lstrip("/"))
        if ".." in name.parts or not name.parts or "\0" in str(name):
            return None
        clean[str(name)] = text
    return options, clean


def compile_case(program, cwd, options, files):
    # Both compilers get the same path, since some answers name it.
    cwd.mkdir()
    try:
        for name, text in files.items():
            (cwd / name).parent.mkdir(parents=True, exist_ok=True)
            (cwd / name).write_bytes(text)
        line = [str(program), "--pretty", "false", "--traceResolution", "false"]  # a trace says which of two threads looked first
        for key, value in options.items():
            if key not in HARNESS and key != "pretty" and value:
                line += [f"--{key}", value.lstrip("/") or "."]  # nothing is written outside of the folder
        if "outdir" not in options:
            line += ["--outDir", "written"]
        if any(PurePosixPath(n).name == "tsconfig.json" for n in files):
            line += ["-p", next(n for n in files if PurePosixPath(n).name == "tsconfig.json")]
        else:
            line += [n for n in files if n.endswith(SOURCE) and "node_modules" not in PurePosixPath(n).parts]
        done = subprocess.run(line, cwd=cwd, stdin=subprocess.DEVNULL, capture_output=True, timeout=120)
        written = {str(p.relative_to(cwd)): p.read_bytes() for p in cwd.rglob("*") if p.is_file()}
        return done.returncode, done.stdout, done.stderr, written
    finally:
        shutil.rmtree(cwd)


def compare(program, path):
    case = read(path)
    if case is None:
        return "skipped", ""
    try:
        with tempfile.TemporaryDirectory() as temp:
            go, blood = (compile_case(x, Path(temp) / "case", *case) for x in (GO, program))
    except OSError as error:  # two files where one is the other's folder
        return "skipped", str(error)
    except subprocess.TimeoutExpired as error:
        return "timed out", str(error.cmd[0])
    if go == blood:
        return "with errors" if go[0] else "without errors", len(go[3]) - len(case[1])
    what = [n for n, a, b in zip(("exit", "stdout", "stderr"), go, blood) if a != b]
    what += sorted(n for n in go[3].keys() | blood[3].keys() if go[3].get(n) != blood[3].get(n))
    if "stdout" in what:
        a, b = go[1].splitlines(), blood[1].splitlines()
        what.append(next((f"{x!r} {y!r}" for x, y in zip(a, b) if x != y), "one has more lines"))
    return "different", f"{', '.join(what)}; exit {go[0]} {blood[0]}; {blood[2][:200]!r}"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("program", type=lambda s: Path(s).resolve(strict=True))
    parser.add_argument("filter", nargs="?", default="")
    parser.add_argument("--every", type=int, default=1, help="only each Nth case")
    parser.add_argument("-j", type=int, default=os.cpu_count())
    args = parser.parse_args()
    paths = sorted(p for p in CASES.rglob("*") if p.is_file() and args.filter in str(p.relative_to(CASES)))[::args.every]
    counts, written = {}, 0
    with ThreadPoolExecutor(args.j) as pool:
        for path, (state, detail) in zip(paths, pool.map(lambda p: compare(args.program, p), paths)):
            if state == "different" and str(path.relative_to(CASES)) in KNOWN:
                state, detail = "different as known", ""  # GitHub would show the text as an error
            counts[state] = counts.get(state, 0) + 1
            if state.startswith("with"):
                written += detail
            else:
                print(f"{state}: {path.relative_to(CASES)} {detail}", flush=True)
    same = counts.get("with errors", 0) + counts.get("without errors", 0)
    print(f"{len(paths)} cases: {same} the same ({counts.get('with errors', 0)} with errors, {written} files written)",
          *(f"{n} {state}" for state, n in counts.items() if not state.startswith("with")), sep=", ")
    return int(not same or bool(counts.get("different") or counts.get("timed out")))


if __name__ == "__main__":
    sys.exit(main())
