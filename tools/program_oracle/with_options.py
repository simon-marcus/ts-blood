"""Build the differential harness against an unmerged options package."""
from pathlib import Path
from tempfile import TemporaryDirectory
import argparse
import shutil
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("options", type=Path, help="directory containing the options package")
parser.add_argument("--out", type=Path, help="isolated build and output directory")
args = parser.parse_args()
here = Path(__file__).resolve().parent
root = here.parents[1]
out = (args.out or root / "out/program").resolve()
out.mkdir(parents=True, exist_ok=True)
members = ["base", "diag", "ast", "syntax", "resolve", "specifiers", "program",
           "bind", "harness", "emit", "check", "transform", "options"]
if not (args.options / "package.blood").is_file():
    parser.error("expected options/package.blood")
with TemporaryDirectory(dir=out) as tmp:
    work = Path(tmp)
    for package in members:
        src = args.options if package == "options" else root / package
        for path in src.rglob("*.blood"):
            target = work / package / path.relative_to(src)
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, target)
    names = ", ".join(f'"{m}"' for m in members)
    (work / "workspace.blood").write_text(
        'Workspace {\n    members: [' + names + ']\n    toolchain: "0.0.19"\n}\n')
    for patch in ("config-adapter.patch", "config-recovery.patch"):
        cmd = ["git", "apply", "--no-index", str(here / patch)]
        if subprocess.run(cmd + ["--reverse", "--check"], cwd=work,
                          stderr=subprocess.DEVNULL).returncode == 0:
            print(f"{patch} already present", flush=True)
        else:
            print(f"Applying {patch} to the isolated copy", flush=True)
            subprocess.run(cmd, cwd=work, check=True)
    subprocess.run(["blood", "build", "harness.main", "-o", str(out / "with-options")],
                   cwd=work, check=True)
