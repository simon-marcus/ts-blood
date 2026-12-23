#!/usr/bin/env python3
"""Compare seeded random type sets with Go before global library discovery."""
import argparse
import difflib
import json
import os
import random
import re
import subprocess
import tempfile
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--mixed", action="store_true", help="include mixed unions that need the template relation checker")
mixed = str(parser.parse_args().mixed).lower()
here = Path(__file__).resolve().parent
os.chdir(here.parents[1])
go = Path(".ref/typescript/tsc").resolve()
checker = go / "internal/checker"
rng = random.Random(20261223)
names = []
for source in (b"".join(p.read_bytes() for p in sorted((go / "internal/bundled/libs").glob("*.d.ts"))),
               Path("out/cases.pack").read_bytes()):
    literals = set(re.findall(rb"""["']([a-zA-Z_][a-zA-Z_0-9]{1,19})["']""", source))
    names.extend(s.decode() for s in rng.sample(sorted(literals), 12))

with tempfile.TemporaryDirectory() as tmp:
    work = Path(tmp)
    # Run after creation of the intrinsics, before global types consume any ids.
    src = (checker / "checker.go").read_text()
    assert src.count("\tc.initializeChecker()") == 1
    (work / "checker.go").write_text(src.replace("\tc.initializeChecker()", "\tc.dumpAlgebra()"))
    (work / "main.go").write_text("""package main
import (
    "os"
    "github.com/microsoft/TypeScript/tsc/internal/checker"
    "github.com/microsoft/TypeScript/tsc/internal/core"
)
func main() {
    options := &core.CompilerOptions{}
    if os.Args[1] == "loose" { options.Strict = core.TSFalse }
    if os.Args[1] == "exact" { options.ExactOptionalPropertyTypes = core.TSTrue }
    checker.RunAlgebra(options)
}
""")
    (work / "program.go").write_text("""package checker
import "github.com/microsoft/TypeScript/tsc/internal/core"
func RunAlgebra(options *core.CompilerOptions) { NewChecker(&emptyProgram{options: options}, nil) }
var algebraNames = []string{""" + ", ".join(map(json.dumps, names)) + "}\nconst mixedSpans = " + mixed + "\n")
    overlay = {checker/"checker.go": work/"checker.go", checker/"zz_algebra.go": here/"algebra.go",
               checker/"zz_program.go": work/"program.go",
               checker/"zz_dump.go": here/"go_types.go", go/"zz_algebra/main.go": work/"main.go"}
    (work/"overlay.json").write_text(json.dumps({"Replace": {str(k): str(v) for k,v in overlay.items()}}))
    subprocess.run(["go", "build", "-overlay", work/"overlay.json", "-o", work/"go", "./zz_algebra"], cwd=go, check=True)
    subprocess.run(["blood", "build", "checkbench.main", "-o", work/"blood", "--dev"], check=True)
    failed = False
    for mode in ("strict", "loose", "exact"):
        expected = subprocess.check_output([work/"go", mode]).splitlines(keepends=True)
        actual = subprocess.check_output([work/"blood", mode, "--algebra", mixed, *names]).splitlines(keepends=True)
        assert len(expected) == 4096 * 4
        if actual != expected:
            failed = True
            for line in difflib.diff_bytes(difflib.unified_diff, expected, actual, b"go", b"blood"):
                os.write(1, line)
        else:
            print(f"{mode}: 4096 unions, intersections, templates and order comparisons each matched")
    raise SystemExit(int(failed))
