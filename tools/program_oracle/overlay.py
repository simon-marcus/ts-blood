"""Extend the original runner overlay without modifying the pinned Go tree."""
import json
from pathlib import Path
import runpy
import sys

here = Path(__file__).resolve().parent
base = here.parent / "oracle"
tmp = Path(sys.argv[1])
runner = runpy.run_path(str(base / "overlay.py"))
overlay = runner["overlay"]
for key in list(overlay):
    if Path(key).name.startswith("oracle_") and Path(key).name not in {
        "oracle_cases.go", "oracle_main.go", "oracle_pack.go",
    }:
        del overlay[key]

# Keep the exact case selection, including the cases the concurrent test
# runner skips. Sample the normal checker policy separately from that override.
cases = (base / "cases.go").read_text()
cases = cases.replace('case "cases":', 'case "program":')
cases = cases.replace('case "ast", "bind", "scan":', 'case "unused":')
cases = cases.replace('dumpFiles(args[1:])', 'panic("usage: oracle program OUT")')
cases = cases.replace('dumpCase(&r, c, payload)', 'dumpProgram(&r, c.result.Program.Program())')
(tmp / "cases.go").write_text(cases)
overlay[str(Path("internal/testrunner/oracle_cases.go").absolute())] = str(tmp / "cases.go")
for package, file in [("testrunner", "dump.go"), ("compiler", "probe.go")]:
    overlay[str(Path("internal", package, "oracle_" + file).absolute())] = str(here / file)

# Execute upstream assignment verbatim, without instantiating a checker.
source = Path("internal/compiler/checkerpool.go")
body = source.read_text()
policy = body[body.index("associations := p.associations"):body.index("p.fileAssociations = make")]
body += """
func (p *checkerPool) oracleAssociations() []int {
checkerCount := len(p.checkers)
""" + policy + """
return associations
}
"""
(tmp / source.name).write_text(body)
overlay[str(source.absolute())] = str(tmp / source.name)
(tmp / "overlay.json").write_text(json.dumps({"Replace": overlay}))
