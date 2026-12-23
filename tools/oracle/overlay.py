"""Instrument the pinned runner in a temporary Go build overlay."""
import json
from pathlib import Path
import sys

src = Path(__file__).resolve().parent
tmp = Path(sys.argv[1]).resolve()
overlay = {}


def patch(path, edits):
    path = Path("internal", path)
    text = path.read_text()
    for old, new in edits:
        if text.count(old) != 1:
            raise SystemExit(f"unexpected upstream source in {path}: {old!r}")
        text = text.replace(old, new)
    output = tmp / path.name
    output.write_text(text)
    overlay[str(path.absolute())] = str(output)


# Keep the upstream enumeration, skip logic and all baseline producers. Neither
# cleaning local/ nor writing diffs is appropriate for a read-only export.
patch("testrunner/compiler_runner.go", [
    ("r.cleanUpLocal(t)", ""),
    ("compilerTest.verifyDiagnostics(t, r.testSuitName)", """
    if harnessutil.OracleProgramOnly {
        exportCase(t, r.testSuitName, compilerTest, &payload)
        return
    }
    compilerTest.verifyDiagnostics(t, r.testSuitName)"""),
    ("compilerTest.verifyUnionOrdering(t)\n\tcompilerTest.verifyParentPointers(t)",
     "exportCase(t, r.testSuitName, compilerTest, &payload)"),
])
patch("testutil/baseline/baseline.go", [
    ("func Run(t *testing.T, fileName string, actual string, opts Options) {",
     """var Run func(t *testing.T, fileName string, actual string, opts Options)

func unusedRun(t *testing.T, fileName string, actual string, opts Options) {"""),
])
patch("testutil/harnessutil/harnessutil.go", [
    ("type CompilationResult struct {", """var OracleProgramOnly bool

type CompilationResult struct {
    OracleFiles map[string]any"""),
    ("result.Symlinks = symlinks", "result.OracleFiles = testfs\n\tresult.Symlinks = symlinks"),
    ("var preErrors []*ast.Diagnostic", """if OracleProgramOnly {
        return &CompilationResult{Host: host, Program: createProgram(t, host, config),
            Options: config.CompilerOptions(), HarnessOptions: harnessOptions}
    }
    var preErrors []*ast.Diagnostic"""),
])
for name in ("main.go", "bind.go", "cases.go", "dump.go", "pack.go"):
    path = src / name
    package = "cmd/oracle" if path.name == "main.go" else "internal/testrunner"
    overlay[str(Path(package, "oracle_" + path.name).absolute())] = str(path)
(tmp / "overlay.json").write_text(json.dumps({"Replace": overlay}))
