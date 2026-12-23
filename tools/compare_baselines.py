#!/usr/bin/env python3
"""Compare diag's plain diagnostic writer with Go's .errors.txt baselines.

The script extracts every plain diagnostic line from the top section of the
reference baselines (file(line,col) lines and fileless lines), reconstructs
each diagnostic's message and arguments from diagnosticMessages.json, emits a
temporary fixture, runs a temporary Blood test that formats each record with
diag.write_format_diagnostic, and compares the bytes with the baselines.
"""

from __future__ import annotations

import glob
import json
import os
import re
import subprocess
import sys
from pathlib import Path

sys.dont_write_bytecode = True

ROOT = Path(__file__).resolve().parents[1]
REF = ROOT / ".ref" / "typescript" / "tsc"
sys.path.insert(0, str(ROOT / "tools" / "gen"))
from messages import convert_property_name  # noqa: E402

WORK = Path("/tmp/ts_blood_diag_parity")
FIXTURE = WORK / "fixture.txt"
GOT = WORK / "got.txt"
TMP_TEST = ROOT / "diag" / "zz_baseline_parity_tmp_tests.blood"

FILE_RE = re.compile(
    r"^(.+)\((\d+),(\d+)\): (warning|error|suggestion|message) (TS|[A-Za-z0-9_.-]+?)(-?\d+): (.*)$"
)
GLOBAL_RE = re.compile(
    r"^(warning|error|suggestion|message) (TS|[A-Za-z0-9_.-]+?)(-?\d+): (.*)$"
)
CAT_BYTE = {"warning": 0, "error": 1, "suggestion": 2, "message": 3}


def extract_args(template: str, text: str):
    parts = re.split(r"(\{\d+\})", template)
    regex = ""
    indices = []
    for part in parts:
        m = re.fullmatch(r"\{(\d+)\}", part)
        if m:
            regex += "(.*?)"
            indices.append(int(m.group(1)))
        else:
            regex += re.escape(part)
    if not indices:
        return [] if text == template else None
    m = re.fullmatch(regex, text, re.S)
    if not m:
        return None
    vals = {}
    for idx, val in zip(indices, m.groups()):
        if idx in vals and vals[idx] != val:
            return None
        vals[idx] = val
    args = [vals.get(i, "") for i in range(max(vals) + 1)]
    out = re.sub(r"\{(\d+)\}", lambda mm: args[int(mm.group(1))], template)
    return args if out == text else None


def hx(b: bytes) -> str:
    return b.hex() if b else "-"


def build_fixture(limit: int | None) -> tuple[list[bytes], dict, list[str]]:
    raw = json.loads((REF / "internal/diagnostics/diagnosticMessages.json").read_text("utf-8"))
    by_code = {}
    for template, info in raw.items():
        code = int(info["code"])
        key = convert_property_name(template, code)[1]
        by_code[code] = (template, key)
    paths = sorted(glob.glob(str(REF / "testdata/baselines/reference/**/*.errors.txt"), recursive=True))
    if limit is not None:
        paths = paths[:limit]
    records: list[str] = []
    expected: list[bytes] = []
    stats = {
        "baselines": len(paths),
        "file_lines": 0,
        "global_lines": 0,
        "external_lines": 0,
        "extract_failed": 0,
        "utf8_failed": 0,
    }
    for p in paths:
        data = Path(p).read_bytes()
        parts = data.split(b"\r\n")
        for line_bytes in parts:
            if line_bytes.startswith(b"==== "):
                break
            if not line_bytes:
                continue
            try:
                line = line_bytes.decode("utf-8")
            except UnicodeDecodeError:
                stats["utf8_failed"] += 1
                continue
            m = FILE_RE.match(line)
            file_name = None
            line_no = 0
            col_no = 0
            kind = 0
            if m:
                file_name, ls, cs, cat, prefix, code_s, msg = m.groups()
                line_no, col_no = int(ls), int(cs)
                stats["file_lines"] += 1
            else:
                m = GLOBAL_RE.match(line)
                if not m:
                    continue
                cat, prefix, code_s, msg = m.groups()
                stats["global_lines"] += 1
            code = int(code_s)
            if code not in by_code:
                stats["extract_failed"] += 1
                continue
            template, key = by_code[code]
            if prefix != "TS":
                stats["external_lines"] += 1
                # External messages are already localized/verbatim text.
                fields = [
                    "1",
                    hx(file_name.encode("utf-8")) if file_name is not None else "-",
                    str(line_no),
                    str(col_no),
                    str(CAT_BYTE[cat]),
                    str(code),
                    hx(prefix.encode("utf-8")),
                    hx(msg.encode("utf-8")),
                ]
            else:
                args = extract_args(template, msg)
                if args is None:
                    stats["extract_failed"] += 1
                    continue
                fields = [
                    "0",
                    hx(file_name.encode("utf-8")) if file_name is not None else "-",
                    str(line_no),
                    str(col_no),
                    str(CAT_BYTE[cat]),
                    str(code),
                    hx(key.encode("ascii")),
                    str(len(args)),
                ]
                fields.extend(hx(a.encode("utf-8")) for a in args)
            records.append(" ".join(fields))
            expected.extend([line_bytes, b"\r\n"])
    (WORK).mkdir(parents=True, exist_ok=True)
    FIXTURE.write_text(str(len(records)) + "\n" + "\n".join(records) + "\n", encoding="utf-8")
    return expected, stats, records


BLOOD_TEST = r'''namespace diag

priv fn parity_hex_val(c: u8) -> u8 {
    if c >= '0' && c <= '9' { c - '0' }
    else if c >= 'a' && c <= 'f' { c - 'a' + 10 }
    else { c - 'A' + 10 }
}

priv fn parity_hex_decode(field: [u8]) -> Vec<u8> {
    let out = Vec.new<u8>()
    if field.len() == 1 && field[0] == '-' {
        return out
    }
    let i: u64 = 0
    while i + 1 < field.len() {
        let hi = parity_hex_val(field[i]).to_u64()
        let lo = parity_hex_val(field[i + 1]).to_u64()
        out.push((hi * 16 + lo).to_u8())
        i += 2
    }
    out
}

priv fn parity_num(field: [u8]) -> u64 {
    let s = std.text.from_utf8_slice(field) ?? "0"
    std.text.parse_u64(s) ?? 0
}

priv fn parity_cat(b: u8) -> Category {
    match b {
        0 => .Warning
        1 => .Error
        2 => .Suggestion
        _ => .Message
    }
}

priv fn parity_category_byte(c: Category) -> u8 {
    match c {
        .Warning => 0
        .Error => 1
        .Suggestion => 2
        .Message => 3
    }
}

test "zz baseline parity" {
    provide { std.sys.Host } {
        let raw = std.sys.Fs.read("/tmp/ts_blood_diag_parity/fixture.txt")?
        let by_key = Map.new<str, Message>()
        let mi: u32 = 1
        while mi <= message_count() {
            let m = message_by_index(mi)
            by_key.insert(Message.key(m), m)
            mi += 1
        }
        let opts = FormattingOptions {
            locale: Locale.default()
            localized: LocalizedTexts.none()
            current_directory: ""
            case_sensitive: false
            new_line: "\r\n"
        }
        let files = TestFiles.new()
        let sink = Diagnostics.new()
        let got = std.bytes.Bytes.new()
        let first_end: u64 = 0
        while first_end < raw.len() && raw[first_end] != '\n' {
            first_end += 1
        }
        let expected_count = parity_num(raw[0..first_end])
        let at: u64 = if first_end < raw.len() { first_end + 1 } else { first_end }
        let processed: u64 = 0
        while at < raw.len() {
            let line_start = at
            while at < raw.len() && raw[at] != '\n' {
                at += 1
            }
            let line_end = at
            if at < raw.len() {
                at += 1
            }
            if line_end <= line_start {
                continue
            }
            let fields = Vec.new<TextSpan>()
            let fs_at = line_start
            let seg_start = line_start
            while fs_at <= line_end {
                if fs_at == line_end || raw[fs_at] == ' ' {
                    if fs_at > seg_start {
                        fields.push(TextSpan { start: seg_start.to_u32(), len: (fs_at - seg_start).to_u32() })
                    }
                    seg_start = fs_at + 1
                }
                fs_at += 1
            }
            let kind = parity_num(raw[fields[0].start.to_u64()..fields[0].start.to_u64() + fields[0].len.to_u64()])
            let file_field = raw[fields[1].start.to_u64()..fields[1].start.to_u64() + fields[1].len.to_u64()]
            let line_no = parity_num(raw[fields[2].start.to_u64()..fields[2].start.to_u64() + fields[2].len.to_u64()])
            let col_no = parity_num(raw[fields[3].start.to_u64()..fields[3].start.to_u64() + fields[3].len.to_u64()])
            let cat_b = parity_num(raw[fields[4].start.to_u64()..fields[4].start.to_u64() + fields[4].len.to_u64()]).to_u8()
            let code = parity_num(raw[fields[5].start.to_u64()..fields[5].start.to_u64() + fields[5].len.to_u64()]).to_i64().to_i32()

            let file_no: u32 = 0
            let pos: u32 = 0
            if file_field.len() != 1 || file_field[0] != '-' {
                let name_bytes = parity_hex_decode(file_field)
                let name = std.text.from_utf8_slice(name_bytes) ?? ""
                let src_buf = std.bytes.Bytes.new()
                let ln: u64 = 1
                while ln < line_no {
                    src_buf.push_byte('\n')
                    ln += 1
                }
                let cn: u64 = 1
                while cn < col_no {
                    src_buf.push_byte(' ')
                    cn += 1
                }
                let src = src_buf.to_str() ?? ""
                file_no = files.add(name, src)
                pos = ((line_no - 1) + (col_no - 1)).to_u32()
            }
            let d = if kind == 0 {
                let key_bytes = parity_hex_decode(raw[fields[6].start.to_u64()..fields[6].start.to_u64() + fields[6].len.to_u64()])
                let key = std.text.from_utf8_slice(key_bytes) ?? ""
                let msg = by_key.lookup_str(key) ?? Message.none()
                assert !msg.is_none()
                let argc = parity_num(raw[fields[7].start.to_u64()..fields[7].start.to_u64() + fields[7].len.to_u64()])
                let args = Vec.new<str>()
                let ai: u64 = 0
                while ai < argc {
                    let f = fields[8 + ai]
                    let ab = parity_hex_decode(raw[f.start.to_u64()..f.start.to_u64() + f.len.to_u64()])
                    args.push(std.text.from_utf8_slice(ab) ?? "")
                    ai += 1
                }
                let diag = sink.new_diagnostic_args(file_no, pos, 0, msg, args.view_of())
                sink.set_category(diag, parity_cat(cat_b))
                diag
            } else {
                let prefix_bytes = parity_hex_decode(raw[fields[6].start.to_u64()..fields[6].start.to_u64() + fields[6].len.to_u64()])
                let prefix = std.text.from_utf8_slice(prefix_bytes) ?? ""
                let text_bytes = parity_hex_decode(raw[fields[7].start.to_u64()..fields[7].start.to_u64() + fields[7].len.to_u64()])
                let text = std.text.from_utf8_slice(text_bytes) ?? ""
                sink.new_external(file_no, pos, 0, prefix, parity_cat(cat_b), code, text)
            }
            write_format_diagnostic(sink, d, files, mut got, opts)
            processed += 1
        }
        assert processed == expected_count
        std.sys.Fs.write("/tmp/ts_blood_diag_parity/got.txt", got.into_vec())?
    }
}
'''


def main() -> int:
    limit = None
    if len(sys.argv) > 1:
        limit = int(sys.argv[1])
    expected_parts, stats, records = build_fixture(limit)
    expected = b"".join(expected_parts)
    print(f"baselines={stats['baselines']} records={len(records)} "
          f"file_lines={stats['file_lines']} global_lines={stats['global_lines']} "
          f"external={stats['external_lines']} extract_failed={stats['extract_failed']} "
          f"utf8_failed={stats['utf8_failed']} expected_bytes={len(expected)}")
    TMP_TEST.write_text(BLOOD_TEST, encoding="utf-8")
    try:
        if GOT.exists():
            GOT.unlink()
        env = os.environ.copy()
        env["PATH"] = str(Path.home() / ".blood" / "bin") + os.pathsep + env.get("PATH", "")
        res = subprocess.run(
            ["blood", "test", "diag", "-k", "zz baseline parity"],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
        )
        if res.returncode != 0 or not GOT.exists():
            print(res.stdout)
            print(res.stderr)
            print("blood test failed", res.returncode)
            return 1
        got = GOT.read_bytes()
        if got == expected:
            print(f"MATCH: {len(records)} diagnostics, {len(got)} bytes identical to Go baselines")
            return 0
        n = min(len(got), len(expected))
        first = next((i for i in range(n) if got[i] != expected[i]), n)
        print(f"MISMATCH: got {len(got)} bytes, want {len(expected)}; first diff at {first}")
        print("got :", repr(got[max(0, first - 80): first + 160]))
        print("want:", repr(expected[max(0, first - 80): first + 160]))
        # Count line-level diffs
        gl = got.split(b"\r\n")
        el = expected.split(b"\r\n")
        bad = 0
        for i in range(min(len(gl), len(el))):
            if gl[i] != el[i]:
                bad += 1
                if bad <= 10:
                    print(f"line {i+1}\n  got : {gl[i]!r}\n  want: {el[i]!r}")
        print(f"mismatching lines (first {min(len(gl),len(el))}): {bad}")
        return 1
    finally:
        if TMP_TEST.exists():
            TMP_TEST.unlink()


if __name__ == "__main__":
    raise SystemExit(main())
