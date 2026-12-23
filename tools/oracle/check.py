"""Run from the repository root after generating the three packs in out/."""
from collections import Counter
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import subprocess
import tempfile

from readpack import Pack, fields


def check_pack(stage):
    path = Path("out", stage + ".pack")
    cases = {}
    files = set()
    references = set()
    counts = Counter()
    with path.open("rb") as stream:
        pack = Pack(stream)
        assert pack.stage.decode() == stage
        end = stream.tell()
        for key, (offset, size) in pack.index.items():
            assert offset == end, key
            end += size
            raw = pack.read(key)
            record = BytesIO(raw)
            if key.startswith("file "):
                digest = key[5:]
                files.add(digest)
                for name, _ in fields(record):
                    if name == "text":
                        break
                assert name == "text" and sha256(raw[:record.tell()]).hexdigest() == digest
                continue
            parts = list(fields(record))
            if key.startswith("case "):
                info = dict(parts)
                assert key == "case " + (info["suite"] + b"/" + info["name"]).decode()
                cases[key] = raw
                counts.update(name for name, _ in parts)
            else:
                assert key == "shared libs" and stage == "cases"
            for name, value in parts:
                if name in ("file", "original", "config", "other"):
                    references.add(value.decode())
        assert end == path.stat().st_size
    assert files == references
    print(stage, len(cases), "cases,", len(files), "files,", dict(counts))
    return cases, files


def check_cli():
    source = (b'\xef\xbb\xbf/** @param x test */\r\nfunction f(x: number,) {'
              b' if (x) return "\xff"; return x }\r\n')
    with tempfile.TemporaryDirectory() as tmp:
        paths = [Path(tmp, "a.ts"), Path(tmp, "b.ts")]
        paths[0].write_bytes(source)
        paths[1].write_bytes(b'class A { #x = 1; }')
        for stage in ("scan", "ast", "bind"):
            result = subprocess.check_output([".ref/bin/oracle", stage, *paths])
            files = list(fields(BytesIO(result)))
            assert [key for key, _ in files] == ["file", "file"]
            parts = list(fields(BytesIO(files[0][1])))
            assert dict(parts)["text"] == source
            if stage == "scan":
                assert dict(parts)["token"].startswith(b"EndOfFile %d " % len(source))
                assert any(v.endswith(b"\n\xff") for k, v in parts if k == "token")
            else:
                assert any(b" JSDoc " in v for k, v in parts if k == "node")
                assert any(b" true 1" in v for k, v in parts if k == "list")
                if stage == "bind":
                    assert {"symbol", "flowRoot", "flow"} <= dict(parts).keys()
                    assert b"\xfe#1@#x" in files[1][1]


if __name__ == "__main__":
    check_cli()
    cases, _ = check_pack("cases")
    ast, ast_files = check_pack("ast")
    bind, bind_files = check_pack("bind")
    assert len(cases) == 14133 and cases.keys() == ast.keys()
    assert ast == bind and ast_files == bind_files
