#!/usr/bin/env python3
"""Generate compact Unicode tables in base/text/unicode_tables.blood from:
  1. .ref/typescript/tsc/internal/stringutil/identifier_parts_generated.go (Unicode 15.1.0)
  2. .ref/typescript/tsc/internal/stringutil/js_case_generated.go (Unicode 15.1.0)
  3. Go's standard library unicode package (ToLower, SimpleFold, Zs)

Run from the repository root:
  python3 tools/gen/gen_unicode.py
"""

from __future__ import annotations

import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
GO_STRUTIL = ROOT / ".ref/typescript/tsc/internal/stringutil"
OUT_FILE = ROOT / "base/text/unicode_tables.blood"


def parse_range_table(src: str, var_name: str) -> list[tuple[int, int, int]]:
    m = re.search(rf"var\s+{re.escape(var_name)}\s*=\s*&unicode\.RangeTable\{{(.*?)\n\}}", src, re.S)
    if not m:
        raise RuntimeError(f"RangeTable {var_name} not found")
    body = m.group(1)
    ranges: list[tuple[int, int, int]] = []
    for rm in re.finditer(r"\{(0x[0-9A-Fa-f]+|\d+),\s*(0x[0-9A-Fa-f]+|\d+),\s*(0x[0-9A-Fa-f]+|\d+)\}", body):
        lo = int(rm.group(1), 0)
        hi = int(rm.group(2), 0)
        stride = int(rm.group(3), 0)
        ranges.append((lo, hi, stride))
    return ranges


def expand_ranges(ranges: list[tuple[int, int, int]]) -> list[int]:
    cps: list[int] = []
    for lo, hi, stride in ranges:
        for cp in range(lo, hi + 1, stride):
            cps.append(cp)
    return cps


def pack_ranges(ranges: list[tuple[int, int, int]]) -> list[int]:
    """Pack (lo, hi, stride) into u64: lo | (hi << 21) | (stride << 42)."""
    packed: list[int] = []
    for lo, hi, stride in ranges:
        assert 0 <= lo <= hi <= 0x10FFFF
        assert 1 <= stride <= 0x1FFFFF
        assert (hi - lo) % stride == 0
        packed.append(lo | (hi << 21) | (stride << 42))
    return packed


def decode_go_string_literal(lit: str) -> list[int]:
    """Decode a Go double-quoted string containing \\uXXXX / \\UXXXXXXXX escapes."""
    assert lit.startswith('"') and lit.endswith('"')
    inner = lit[1:-1]
    out: list[int] = []
    i = 0
    while i < len(inner):
        if inner[i] == "\\":
            if inner[i + 1] == "u":
                out.append(int(inner[i + 2 : i + 6], 16))
                i += 6
            elif inner[i + 1] == "U":
                out.append(int(inner[i + 2 : i + 10], 16))
                i += 10
            else:
                raise RuntimeError(f"Unexpected escape in {lit!r} at {i}")
        else:
            out.append(ord(inner[i]))
            i += 1
    return out


def parse_js_case_mappings(src: str) -> tuple[list[tuple[int, list[int], list[int]]], list[tuple[int, list[int]]]]:
    m = re.search(r"var\s+specialCasingMappings\s*=\s*map\[rune\]specialCasingMapping\{(.*?)\n\}", src, re.S)
    if not m:
        raise RuntimeError("specialCasingMappings not found")
    body = m.group(1)
    entries: list[tuple[int, list[int], list[int]]] = []
    final_sigmas: list[tuple[int, list[int]]] = []
    pat = re.compile(
        r"(0x[0-9A-Fa-f]+):\s*\{lower:\s*(\"[^\"]*\"),\s*upper:\s*(\"[^\"]*\")"
        r"(?:,\s*conditionalLower:\s*(\"[^\"]*\"))?,\s*condition:\s*(\w+)\},"
    )
    for em in pat.finditer(body):
        cp = int(em.group(1), 16)
        lower = decode_go_string_literal(em.group(2))
        upper = decode_go_string_literal(em.group(3))
        cond_lower_s = em.group(4)
        cond = em.group(5)
        entries.append((cp, lower, upper))
        if cond != "specialCasingConditionNone":
            assert cond == "specialCasingConditionFinalSigma", f"Unexpected condition {cond}"
            assert cond_lower_s is not None
            final_sigmas.append((cp, decode_go_string_literal(cond_lower_s)))
    entries.sort(key=lambda e: e[0])
    return entries, final_sigmas


def query_go_unicode() -> dict:
    go_code = r"""package main

import (
	"encoding/json"
	"os"
	"unicode"
)

type Out struct {
	Version string    `json:"version"`
	Lowers  [][2]int  `json:"lowers"`
	Folds   [][2]int  `json:"folds"`
	Zs      []int     `json:"zs"`
}

func main() {
	var out Out
	out.Version = unicode.Version
	for r := rune(0); r <= unicode.MaxRune; r++ {
		lo := unicode.ToLower(r)
		if lo != r {
			out.Lowers = append(out.Lowers, [2]int{int(r), int(lo)})
		}
		// Compute minimum rune in SimpleFold equivalence class.
		minR := r
		cur := unicode.SimpleFold(r)
		for cur != r {
			if cur < minR {
				minR = cur
			}
			cur = unicode.SimpleFold(cur)
		}
		if minR != r {
			out.Folds = append(out.Folds, [2]int{int(r), int(minR)})
		}
		if unicode.Is(unicode.Zs, r) {
			out.Zs = append(out.Zs, int(r))
		}
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(out); err != nil {
		panic(err)
	}
}
"""
    with tempfile.TemporaryDirectory() as td:
        p = Path(td) / "dump_unicode.go"
        p.write_text(go_code, encoding="utf-8")
        res = subprocess.run(["go", "run", str(p)], capture_output=True, text=True, check=True)
        return json.loads(res.stdout)


def fmt_u64_array(name: str, vals: list[int], per_line: int = 4) -> str:
    lines = [f"priv const {name}: [u64; {len(vals)}] = ["]
    for i in range(0, len(vals), per_line):
        chunk = ", ".join(f"0x{v:016x}u64" for v in vals[i : i + per_line])
        lines.append(f"    {chunk},")
    lines.append("]")
    return "\n".join(lines)


def fmt_u32_array(name: str, vals: list[int], per_line: int = 8) -> str:
    lines = [f"priv const {name}: [u32; {len(vals)}] = ["]
    for i in range(0, len(vals), per_line):
        chunk = ", ".join(f"0x{v:x}u32" for v in vals[i : i + per_line])
        lines.append(f"    {chunk},")
    lines.append("]")
    return "\n".join(lines)


def fmt_u8_array(name: str, vals: bytes, per_line: int = 16) -> str:
    lines = [f"priv const {name}: [u8; {len(vals)}] = ["]
    for i in range(0, len(vals), per_line):
        chunk = ", ".join(f"0x{b:02x}u8" for b in vals[i : i + per_line])
        lines.append(f"    {chunk},")
    lines.append("]")
    return "\n".join(lines)


def main() -> None:
    id_src = (GO_STRUTIL / "identifier_parts_generated.go").read_text(encoding="utf-8")
    case_src = (GO_STRUTIL / "js_case_generated.go").read_text(encoding="utf-8")

    id_start_ranges = parse_range_table(id_src, "unicodeESNextIdentifierStart")
    id_part_ranges = parse_range_table(id_src, "unicodeESNextIdentifierPart")
    cased_ranges = parse_range_table(case_src, "unicodeCasedRanges")
    case_ignorable_ranges = parse_range_table(case_src, "unicodeCaseIgnorableRanges")
    js_entries, final_sigmas = parse_js_case_mappings(case_src)

    # Verify ASCII subsets for fast paths.
    id_start_ascii = {cp for cp in expand_ranges(id_start_ranges) if cp < 128}
    expected_start_ascii = set(range(ord("A"), ord("Z") + 1)) | set(range(ord("a"), ord("z") + 1))
    assert id_start_ascii == expected_start_ascii, f"Unexpected ASCII ID_Start: {id_start_ascii}"

    id_part_ascii = {cp for cp in expand_ranges(id_part_ranges) if cp < 128}
    expected_part_ascii = expected_start_ascii | set(range(ord("0"), ord("9") + 1)) | {ord("_")}
    assert id_part_ascii == expected_part_ascii, f"Unexpected ASCII ID_Part: {id_part_ascii}"

    # Verify Final_Sigma is exclusively U+03A3 -> U+03C2.
    assert final_sigmas == [(0x03A3, [0x03C2])], f"Unexpected Final_Sigma entries: {final_sigmas}"

    # Filter out ASCII-only ranges from ID_Start / ID_Part since ASCII uses inline fast path.
    def strip_ascii_ranges(ranges: list[tuple[int, int, int]]) -> list[tuple[int, int, int]]:
        out: list[tuple[int, int, int]] = []
        for lo, hi, stride in ranges:
            if hi < 128:
                continue
            if lo < 128:
                while lo < 128:
                    lo += stride
            if lo <= hi:
                out.append((lo, hi, stride))
        return out

    id_start_non_ascii = pack_ranges(strip_ascii_ranges(id_start_ranges))
    id_part_non_ascii = pack_ranges(strip_ascii_ranges(id_part_ranges))
    cased_packed = pack_ranges(cased_ranges)
    case_ignorable_packed = pack_ranges(case_ignorable_ranges)

    # Pack JS special casing mappings.
    # Single code point => value is cp (bit 31 == 0).
    # Multi code point => 0x80000000 | (offset << 8) | byte_len into JS_CASE_MULTI.
    js_keys: list[int] = []
    js_lower: list[int] = []
    js_upper: list[int] = []
    multi_buf = bytearray()
    multi_cache: dict[bytes, int] = {}

    def encode_target(cps: list[int]) -> int:
        if len(cps) == 1:
            assert cps[0] <= 0x10FFFF
            return cps[0]
        raw = "".join(chr(c) for c in cps).encode("utf-8")
        if raw in multi_cache:
            return multi_cache[raw]
        off = len(multi_buf)
        assert off < (1 << 23) and len(raw) <= 255
        multi_buf.extend(raw)
        val = 0x80000000 | (off << 8) | len(raw)
        multi_cache[raw] = val
        return val

    for cp, lo_cps, up_cps in js_entries:
        js_keys.append(cp)
        js_lower.append(encode_target(lo_cps))
        js_upper.append(encode_target(up_cps))

    # Query Go stdlib unicode tables.
    go_uni = query_go_unicode()
    go_lower_keys = [k for k, _ in go_uni["lowers"] if k >= 128]
    go_lower_vals = [v for k, v in go_uni["lowers"] if k >= 128]
    # Verify ASCII lowers are exactly 'A'..'Z' -> 'a'..'z'.
    ascii_lowers = [(k, v) for k, v in go_uni["lowers"] if k < 128]
    assert ascii_lowers == [(c, c + 32) for c in range(ord("A"), ord("Z") + 1)]

    # For SimpleFold, keep ALL entries (including 'a'..'z' -> 'A'..'Z' and Kelvin/Long-s)
    # Wait: canonical fold maps every rune in an equivalence class to the minimum rune in the class.
    # For ASCII, 'a'..'z' fold to 'A'..'Z' (and U+212A folds to 'K' = 0x4B, U+017F folds to 'S' = 0x53!).
    # So we keep only non-ASCII keys in the table, and handle ASCII 'a'..'z' -> 'A'..'Z' inline!
    # Let's verify that for all ASCII r < 128, min_fold(r) is (r - 32) for 'a'..'z' and r otherwise!
    for k, v in go_uni["folds"]:
        if k < 128:
            assert ord("a") <= k <= ord("z") and v == k - 32, f"Unexpected ASCII fold {k:#x} -> {v:#x}"
    go_fold_keys = [k for k, _ in go_uni["folds"] if k >= 128]
    go_fold_vals = [v for k, v in go_uni["folds"] if k >= 128]

    zs_expected = [
        0x0020, 0x00A0, 0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004,
        0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x202F, 0x205F, 0x3000,
    ]
    assert go_uni["zs"] == zs_expected, f"Unexpected unicode.Zs: {go_uni['zs']}"

    # Emit Blood source.
    parts = [
        "// Code generated by tools/gen/gen_unicode.py. DO NOT EDIT.",
        "// Identifier and JS casing tables: Unicode 15.1.0 (matching Go tsc internal/stringutil).",
        f"// Go unicode.ToLower / unicode.SimpleFold tables: Unicode {go_uni['version']} (matching Go stdlib).",
        "namespace base.text",
        "",
        "/// Binary search a packed `(lo | (hi << 21) | (stride << 42))` range table.",
        "priv fn in_packed_ranges(ch: u32, ranges: [u64]) -> bool {",
        "    let lo_idx: u64 = 0",
        "    let hi_idx: u64 = ranges.len()",
        "    while lo_idx < hi_idx {",
        "        let mid: u64 = lo_idx + ((hi_idx - lo_idx) >> 1)",
        "        let entry: u64 = ranges[mid]",
        "        let rlo: u32 = (entry & 0x1F_FFFFu64).to_u32()",
        "        let rhi: u32 = ((entry >> 21) & 0x1F_FFFFu64).to_u32()",
        "        if ch < rlo {",
        "            hi_idx = mid",
        "        } else if ch > rhi {",
        "            lo_idx = mid + 1",
        "        } else {",
        "            let stride: u32 = ((entry >> 42) & 0x1F_FFFFu64).to_u32()",
        "            return stride == 1 || (ch - rlo) % stride == 0",
        "        }",
        "    }",
        "    false",
        "}",
        "",
        "/// Binary search a sorted `[u32]` key table; returns index or `keys.len()` if absent.",
        "priv fn find_u32_key(key: u32, keys: [u32]) -> u64 {",
        "    let lo: u64 = 0",
        "    let hi: u64 = keys.len()",
        "    while lo < hi {",
        "        let mid: u64 = lo + ((hi - lo) >> 1)",
        "        let k: u32 = keys[mid]",
        "        if key < k {",
        "            hi = mid",
        "        } else if key > k {",
        "            lo = mid + 1",
        "        } else {",
        "            return mid",
        "        }",
        "    }",
        "    keys.len()",
        "}",
        "",
        "/// Reports whether `ch` has Unicode ID_Start (or Other_ID_Start), matching Go's IsUnicodeIdentifierStart.",
        "pub fn is_unicode_identifier_start(ch: u32) -> bool {",
        "    if ch < 128 {",
        "        return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')",
        "    }",
        "    in_packed_ranges(ch, ID_START_RANGES)",
        "}",
        "",
        "/// Reports whether `ch` has Unicode ID_Continue (or ID_Start), matching Go's IsUnicodeIdentifierPart.",
        "pub fn is_unicode_identifier_part(ch: u32) -> bool {",
        "    if ch < 128 {",
        "        return (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_'",
        "    }",
        "    in_packed_ranges(ch, ID_PART_RANGES)",
        "}",
        "",
        "priv fn is_sigma_cased(ch: u32) -> bool {",
        "    in_packed_ranges(ch, UNICODE_CASED_RANGES)",
        "}",
        "",
        "priv fn is_unicode_case_ignorable(ch: u32) -> bool {",
        "    in_packed_ranges(ch, UNICODE_CASE_IGNORABLE_RANGES)",
        "}",
        "",
        "/// Go's `unicode.ToLower(r)` for Unicode " + go_uni["version"] + ".",
        "pub fn go_to_lower_rune(ch: u32) -> u32 {",
        "    if ch < 128 {",
        "        if ch >= 'A' && ch <= 'Z' { return ch + 32 }",
        "        return ch",
        "    }",
        "    let idx: u64 = find_u32_key(ch, GO_LOWER_KEYS)",
        "    if idx < GO_LOWER_KEYS.len() { return GO_LOWER_VALS[idx] }",
        "    ch",
        "}",
        "",
        "/// Canonical representative (minimum code point) of Go's `unicode.SimpleFold` equivalence class.",
        "pub fn go_fold_rune(ch: u32) -> u32 {",
        "    if ch < 128 {",
        "        if ch >= 'a' && ch <= 'z' { return ch - 32 }",
        "        return ch",
        "    }",
        "    let idx: u64 = find_u32_key(ch, GO_FOLD_KEYS)",
        "    if idx < GO_FOLD_KEYS.len() { return GO_FOLD_VALS[idx] }",
        "    ch",
        "}",
        "",
        "/// Reports whether `ch` is in Go's `unicode.Zs` (Space_Separator) category.",
        "pub fn is_unicode_zs(ch: u32) -> bool {",
        "    match ch {",
        "        0x0020 | 0x00A0 | 0x1680 | 0x2000 | 0x2001 | 0x2002 | 0x2003 | 0x2004",
        "        | 0x2005 | 0x2006 | 0x2007 | 0x2008 | 0x2009 | 0x200A | 0x202F | 0x205F | 0x3000 => true,",
        "        _ => false,",
        "    }",
        "}",
        "",
        fmt_u64_array("ID_START_RANGES", id_start_non_ascii),
        "",
        fmt_u64_array("ID_PART_RANGES", id_part_non_ascii),
        "",
        fmt_u64_array("UNICODE_CASED_RANGES", cased_packed),
        "",
        fmt_u64_array("UNICODE_CASE_IGNORABLE_RANGES", case_ignorable_packed),
        "",
        fmt_u32_array("JS_CASE_KEYS", js_keys),
        "",
        fmt_u32_array("JS_CASE_LOWER", js_lower),
        "",
        fmt_u32_array("JS_CASE_UPPER", js_upper),
        "",
        fmt_u8_array("JS_CASE_MULTI", bytes(multi_buf)),
        "",
        fmt_u32_array("GO_LOWER_KEYS", go_lower_keys),
        "",
        fmt_u32_array("GO_LOWER_VALS", go_lower_vals),
        "",
        fmt_u32_array("GO_FOLD_KEYS", go_fold_keys),
        "",
        fmt_u32_array("GO_FOLD_VALS", go_fold_vals),
        "",
    ]

    OUT_FILE.parent.mkdir(parents=True, exist_ok=True)
    OUT_FILE.write_text("\n".join(parts), encoding="utf-8")
    print(
        f"Wrote {OUT_FILE}: "
        f"id_start={len(id_start_non_ascii)}, id_part={len(id_part_non_ascii)}, "
        f"cased={len(cased_packed)}, ignorable={len(case_ignorable_packed)}, "
        f"js_case={len(js_keys)} (multi={len(multi_buf)}B), "
        f"go_lower={len(go_lower_keys)}, go_fold={len(go_fold_keys)}"
    )


if __name__ == "__main__":
    main()
