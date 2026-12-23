#!/usr/bin/env python3
"""Check Blood AST operations against Go trees, independently of the Blood parser."""
import io
import json
import re
import struct
import subprocess
import sys
import tempfile
from itertools import islice
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.dont_write_bytecode = True
sys.path.insert(0, str(ROOT))
from tools.gen.gen_ast import GO, layout
from tools.oracle.readpack import Pack, fields


def inputs():
    # The Go test calls ParseTypeScript(input, false) even for JSX examples.
    tests = (GO / "ast/deepclone_test.go").read_text()
    literals = re.findall(r'input: (`[^`]*`|"(?:[^"\\]|\\.)*")', tests)
    assert len(literals) == tests.count("input:")
    print(f"Go deep clone examples: {len(literals)}", flush=True)
    for literal in literals:
        text = json.loads(literal) if literal.startswith('"') else literal[1:-1]
        yield b"/main.ts", b"ScriptKindTS", text.encode()
    with (ROOT / "out/ast.pack").open("rb") as stream:
        pack = Pack(stream)
        for key in pack.index:
            if key.startswith("file "):
                header = dict(islice(fields(io.BytesIO(pack.read(key))), 4))
                yield header["path"], header["scriptKind"], header["text"]


def verify(tmp):
    tsc = GO.parent.resolve()
    # Import internal packages without writing to the reference checkout.
    overlay = {str(tsc / "astprobe/main.go"): str(Path(__file__).with_name("oracle.go").resolve())}
    (tmp / "overlay.json").write_text(json.dumps({"Replace": overlay}))
    slots = {k: [name, *args] for k, (name, args, *_) in layout().items()
             if args and k not in ("FlowSwitchClauseData", "FlowReduceLabelData")}
    (tmp / "layout.json").write_text(json.dumps(slots))
    with (tmp / "inputs").open("w+b") as data, (tmp / "trees").open("wb") as trees:
        for case in inputs():
            for value in case:
                data.write(struct.pack("<I", len(value)))
                data.write(value)
        data.seek(0)
        subprocess.run(["go", "run", f"-overlay={tmp / 'overlay.json'}", "./astprobe", tmp / "layout.json"],
                       cwd=tsc, stdin=data, stdout=trees, check=True)
    subprocess.run(["blood", "build", "astbench.main", "-o", tmp / "check"], cwd=ROOT, check=True)
    subprocess.run([tmp / "check", tmp / "trees"], check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        verify(Path(directory))
