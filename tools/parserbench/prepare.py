"""Prepare a read-only Go build overlay and a pack of independent checker-sized inputs."""
import io
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[2]
ref = (root / ".ref/typescript/tsc").resolve()
out = (root / "out/parser").resolve()
out.mkdir(exist_ok=True, parents=True)
sys.path.insert(0, str(root / "tools/oracle"))
from readpack import fields

overlay = out / "bench-overlay.json"
overlay.write_text(json.dumps({"Replace": {
    str(ref / "cmd/bloodparserbench/main.go"): str(root / "tools/parserbench/main.go")
}}))
subprocess.run(["go", "build", "-overlay", overlay, "-o", out / "go-parser", "./cmd/bloodparserbench"], cwd=ref, check=True)


def field(name, data):
    return f"@field {name} {len(data)}\n".encode() + data + b"\n"


checker = ref / "testdata/fixtures/compiler/checker.ts"
# Compile just the pack runner in a separate overlay. Other tools may use .ref/bin/oracle.
subprocess.run([sys.executable, "-B", root / "tools/oracle/overlay.py", out], cwd=ref, check=True)
runner = out / "overlay.json"
mapping = json.loads(runner.read_text())["Replace"]
mapping = {k: v for k, v in mapping.items() if not Path(k).name.startswith("oracle_") or
           Path(v).name in {"main.go", "pack.go", "cases.go", "dump.go", "bind.go"}}
runner.write_text(json.dumps({"Replace": mapping}))
subprocess.run(["go", "build", "-overlay", runner, "-o", out / "ast-oracle", "./cmd/oracle"], cwd=ref, check=True)
raw = subprocess.check_output([out / "ast-oracle", "ast", checker], cwd=ref)
[(tag, record)] = fields(io.BytesIO(raw))
assert tag == "file"
# Multiple index entries can address a single immutable record. Each request still parses anew.
index = b"".join(f"file checker-{i}\t0\t{len(record)}\n".encode() for i in range(os.cpu_count() or 1))
(out / "checker.pack").write_bytes(field("stage", b"ast") + field("index", index) + record)
