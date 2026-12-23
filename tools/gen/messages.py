#!/usr/bin/env python3
"""Generate diag/messages.blood and diag/loc/*.json.gz from the reference files.

The reference checkout lives in .ref/ (tools/setup.sh).  Run from anywhere:

    python3 tools/gen/messages.py

Only Python's standard library is used.
"""

from __future__ import annotations

import gzip
import hashlib
import io
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
REF = ROOT / ".ref" / "typescript" / "tsc" / "internal" / "diagnostics"
OUT_MESSAGES = ROOT / "diag" / "messages.blood"
OUT_LOC = ROOT / "diag" / "loc"

MULTIPLE_UNDERSCORE_RE = re.compile(r"_+")
LEADING_UNDERSCORE_UNLESS_DIGIT_RE = re.compile(r"^_+(\D)")
TRAILING_UNDERSCORE_RE = re.compile(r"_$")

CATEGORY_NAMES = {
    "Error": "Error",
    "Warning": "Warning",
    "Suggestion": "Suggestion",
    "Message": "Message",
}


def convert_property_name(orig_name: str, code: int) -> tuple[str, str]:
    """Port of diagnostics/generate.go convertPropertyName."""
    out = []
    for ch in orig_name:
        if ch == "*":
            out.append("_Asterisk")
        elif ch == "/":
            out.append("_Slash")
        elif ch == ":":
            out.append("_Colon")
        elif not (ch.isalpha() or ch.isdigit()):
            out.append("_")
        else:
            out.append(ch)
    var_name = "".join(out)
    var_name = MULTIPLE_UNDERSCORE_RE.sub("_", var_name)
    var_name = LEADING_UNDERSCORE_UNLESS_DIGIT_RE.sub(r"\1", var_name)
    var_name = TRAILING_UNDERSCORE_RE.sub("", var_name)
    key = var_name[:100] + "_" + str(code)
    if not (var_name[0].isupper()):
        if var_name[0] == "_":
            var_name = "X" + var_name
        else:
            var_name = "X_" + var_name
    return var_name, key


def blood_string(text: str) -> str:
    if any(ord(c) < 32 or ord(c) >= 127 for c in text):
        raise ValueError(f"unexpected character in message text: {text!r}")
    # Blood string literals accept \\, \" and \t/\n/\r.  The message texts only
    # contain quotes and backslashes among the characters needing escapes.
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def read_messages() -> list[dict]:
    raw_path = REF / "diagnosticMessages.json"
    gen_path = REF / "diagnosticMessages.generated.json"
    if not raw_path.exists():
        sys.exit(f"missing {raw_path}; run tools/setup.sh first")
    if not gen_path.exists():
        sys.exit(f"missing {gen_path}; run tools/setup.sh first")

    with raw_path.open(encoding="utf-8") as f:
        raw = json.load(f)
    with gen_path.open(encoding="utf-8") as f:
        generated = json.load(f)

    messages = []
    seen_codes: dict[int, str] = {}
    for text, info in raw.items():
        code = int(info["code"])
        if code in seen_codes:
            sys.exit(
                f"diagnostics {seen_codes[code]!r} and {text!r} both use code {code}"
            )
        seen_codes[code] = text
        var_name, key = convert_property_name(text, code)
        generated_key_text = generated.get(key)
        if generated_key_text != text:
            sys.exit(
                f"diagnosticMessages.generated.json disagrees for {key}: "
                f"got {generated_key_text!r}, want {text!r}"
            )
        category = CATEGORY_NAMES.get(info["category"])
        if category is None:
            sys.exit(f"unknown diagnostic category {info['category']!r} for {text!r}")
        flags = 0
        if info.get("reportsUnnecessary"):
            flags |= 1
        if info.get("elidedInCompatabilityPyramid"):
            flags |= 2
        if info.get("reportsDeprecated"):
            flags |= 4
        const_name = var_name.upper()
        if not re.fullmatch(r"[A-Z][A-Z0-9_]*", const_name):
            sys.exit(f"bad constant name {const_name!r} from {text!r}")
        if len(const_name) > 128:
            # Blood identifiers are at most 128 bytes (docs/blood-notes.md).
            digest = hashlib.sha256(const_name.encode("ascii")).hexdigest()[:9]
            const_name = const_name[:118] + "_" + digest
        messages.append(
            {
                "code": code,
                "category": category,
                "key": key,
                "text": text,
                "flags": flags,
                "const_name": const_name,
            }
        )

    if len(generated) != len(messages):
        sys.exit(
            f"generated message count {len(generated)} != raw count {len(messages)}"
        )
    for m in messages:
        if generated.get(m["key"]) != m["text"]:
            sys.exit(f"generated key {m['key']} does not match text")

    messages.sort(key=lambda m: m["code"])
    names = [m["const_name"] for m in messages]
    if len(set(names)) != len(names):
        sys.exit("duplicate Blood constant names after uppercasing")
    if len(messages) + 1 > 65535:
        sys.exit("too many messages for Message.id: u16")
    return messages


def write_messages(messages: list[dict]) -> None:
    lines = [
        "// Code generated by tools/gen/messages.py; DO NOT EDIT.",
        "namespace diag",
        "",
        "/// A diagnostic message in the baked table; `id` 0 is no message.",
        "@derive(Copy, Eq)",
        "pub struct Message { id: u16 }",
        "",
        "/// One entry of the baked message table.  Bit flags: 1 reports",
        "/// unnecessary, 2 elided in compatibility pyramid, 4 reports deprecated.",
        "struct MessageInfo {",
        "    code: i32",
        "    category: Category",
        "    key: str",
        "    text: str",
        "    flags: u8",
        "}",
        "",
        f"const MESSAGES: [MessageInfo; {len(messages) + 1}] = [",
        '    MessageInfo { code: 0, category: Category.Error, key: "", text: "", flags: 0 },',
    ]
    for i, m in enumerate(messages, start=1):
        lines.append(
            "    MessageInfo { code: %d, category: Category.%s, key: %s, text: %s, flags: %d },"
            % (
                m["code"],
                m["category"],
                blood_string(m["key"]),
                blood_string(m["text"]),
                m["flags"],
            )
        )
    lines.append("]")
    lines.append("")
    for i, m in enumerate(messages, start=1):
        lines.append(f"pub const {m['const_name']}: Message = Message {{ id: {i} }}")
    lines.append("")
    OUT_MESSAGES.write_text("\n".join(lines), encoding="utf-8")


def write_locales(messages: list[dict]) -> None:
    known_keys = {m["key"] for m in messages}
    loc_src = REF / "loc"
    if not loc_src.is_dir():
        sys.exit(f"missing {loc_src}")
    OUT_LOC.mkdir(parents=True, exist_ok=True)
    written = 0
    for handback_path in sorted(loc_src.glob("*.generated.json")):
        tag = handback_path.name[: -len(".generated.json")]
        with handback_path.open(encoding="utf-8") as f:
            handback = json.load(f)
        active = {k: v for k, v in handback.items() if k in known_keys}
        if not active:
            continue
        ordered = {k: active[k] for k in sorted(active)}
        payload = json.dumps(ordered, ensure_ascii=False, separators=(",", ":")).encode(
            "utf-8"
        )
        # Compare with the reference's distributed archive when it exists, to
        # make sure filtering and ordering match Go's generate.go exactly.
        go_gz = loc_src / (tag + ".json.gz")
        if go_gz.exists():
            with gzip.open(go_gz, "rb") as f:
                go_payload = f.read()
            if json.loads(go_payload) != ordered:
                sys.exit(f"locale {tag}: generated map differs from Go archive")
        buf = io.BytesIO()
        with gzip.GzipFile(
            filename="", mode="wb", fileobj=buf, compresslevel=9, mtime=0
        ) as gz:
            gz.write(payload)
        (OUT_LOC / (tag + ".json.gz")).write_bytes(buf.getvalue())
        written += 1
    if written == 0:
        sys.exit(f"no locale handbacks found in {loc_src}")
    print(f"wrote {written} locale archives to {OUT_LOC}")


def main() -> None:
    messages = read_messages()
    write_messages(messages)
    print(f"wrote {len(messages)} messages to {OUT_MESSAGES}")
    write_locales(messages)


if __name__ == "__main__":
    main()
