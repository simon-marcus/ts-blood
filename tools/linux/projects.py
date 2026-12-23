"""Public inputs. One work directory and one dependency install per repository."""
import json
from pathlib import Path
import re
import subprocess
import sys

REPOS = {
    "excalidraw": ("excalidraw/excalidraw", "c2afe49b0c37eef1983e65fc6a4a15d873a1fd0c"),
    "playwright": ("microsoft/playwright", "fc76d166768430e7303e7580ba1dfdf9b0fb06a0"),
    "trpc": ("trpc/trpc", "cc244082da130563811707d8d3bd0bbfef1c99dd"),
    "typeorm": ("typeorm/typeorm", "a68efbacdfceca3f2b76ffcbdf7de7c1ab8b09a5"),
    "t3code": ("pingdotgg/t3code", "ce9b60078923f519a6cd412e7fe457f7255d8d59"),
    "sentry": ("getsentry/sentry", "1ff901467848d4c8eb63fe9778677e1d5baa0fc2"),
    "vscode": ("microsoft/vscode", "9679c5893a9a8a034166943bf8f822dd612aa851"),
}
# Project name -> tsconfig relative to checkout
CONFIGS = {
    "excalidraw": {"excalidraw": "tsconfig.bench.json"},
    "playwright": {"playwright": "tsconfig.json"},
    "trpc": {"trpc-server": "packages/server/tsconfig.json", "trpc": "tsconfig.json"},
    "typeorm": {"typeorm": "packages/typeorm/tsconfig.json"},
    "t3code": {f"t3-{p.split('/')[-1]}": f"{p}/tsconfig.json" for p in (
        "packages/shared", "packages/client-runtime", "apps/mobile", "apps/web", "apps/server")},
    "sentry": {"sentry": "tsconfig.json"},
    "vscode": {"vscode": "src/tsconfig.json"},
}
ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "out/linux"


def install(name):
    slug, sha = REPOS[name]
    cwd = OUT / name
    cwd.mkdir(parents=True)

    def run(*args):
        subprocess.run(args, cwd=cwd, check=True)

    run("git", "init", "-q")
    run("git", "fetch", "--depth=1", f"https://github.com/{slug}.git", sha)
    run("git", "checkout", "--detach", sha)
    if (cwd / "pnpm-lock.yaml").exists():
        manager = json.loads((cwd / "package.json").read_text())["packageManager"]
        if not re.fullmatch(r"pnpm@\d+\.\d+\.\d+", manager):
            raise ValueError(manager)
        prefix = OUT / "manager"
        subprocess.run(["npm", "install", "--prefix", prefix, "--ignore-scripts",
                        "--no-audit", "--no-fund", manager], cwd=ROOT, check=True)
        # pnpm 12's postinstall normally replaces an empty shim with the
        # platform executable. Call the packaged binary directly instead.
        modules = prefix / "node_modules"
        pnpm = modules / ("@pnpm/exe.linux-x64/pnpm" if manager.startswith("pnpm@12.") else ".bin/pnpm")
        run(pnpm, "install", "--ignore-scripts", "--ignore-pnpmfile", "--frozen-lockfile")
    else:
        run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
    if name == "excalidraw":
        # TS 7 removed baseUrl. This project has no paths to rebase.
        config = json.loads((cwd / "tsconfig.json").read_text())
        del config["compilerOptions"]["baseUrl"]
        (cwd / "tsconfig.bench.json").write_text(json.dumps(config))
    if name == "t3code":
        # Exclude the optional Effect language service from both compilers.
        (cwd / "tsconfig.effect.json").write_text("{}")


if __name__ == "__main__":
    install(sys.argv[1])
