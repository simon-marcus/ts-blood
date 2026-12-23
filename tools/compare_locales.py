#!/usr/bin/env python3
"""Compare diag's locale matching with Go's x/text matcher on a large corpus.

Builds tools/oracle/locale_check_oracle.go (Go's language.Parse + NewMatcher
over the 13 diagnostic locales), writes /tmp/locale_expected.txt, runs a
temporary Blood test that calls diag.locale_parse on every line, and checks
that Locale.index agrees on all cases (including malformed tags' partial
matches, because Go callers ignore Parse's ok flag the same way).
"""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EXPECTED = Path("/tmp/locale_expected.txt")
TMP_TEST = ROOT / "diag" / "zz_locale_parity_tmp_tests.blood"

BLOOD_TEST = r'''namespace diag

priv fn lp_num(field: [u8]) -> u64 {
    let s = std.text.from_utf8_slice(field) ?? "0"
    std.text.parse_u64(s) ?? 0
}

test "zz locale parity" {
    provide { std.sys.Host } {
        let raw = std.sys.Fs.read("/tmp/locale_expected.txt")?
        let at: u64 = 0
        let total: u64 = 0
        let bad: u64 = 0
        let report = std.bytes.Bytes.new()
        while at < raw.len() {
            let ls = at
            while at < raw.len() && raw[at] != '\n' { at += 1 }
            let le = at
            if at < raw.len() { at += 1 }
            if le <= ls { continue }
            let tab: u64 = ls
            while tab < le && raw[tab] != '\t' { tab += 1 }
            let name = raw[ls..tab]
            let want = lp_num(raw[tab + 1..le])
            let loc_str = std.text.from_utf8_slice(name) ?? ""
            let (loc, _ok) = locale_parse(loc_str)
            let got = Locale.index(loc).to_u64()
            total += 1
            if got != want {
                bad += 1
                if bad <= 50 {
                    report.push_str(loc_str)
                    report.push_byte(' ')
                    report.push_u64(got)
                    report.push_byte(' ')
                    report.push_u64(want)
                    report.push_byte('\n')
                }
            }
        }
        if bad > 0 {
            std.sys.Fs.write("/tmp/locale_bad.txt", report.into_vec())?
        }
        assert total > 0
        assert bad == 0
    }
}
'''


def main() -> int:
    env = os.environ.copy()
    env["PATH"] = str(Path.home() / ".blood" / "bin") + os.pathsep + env.get("PATH", "")
    with EXPECTED.open("wb") as f:
        res = subprocess.run(
            [str(ROOT / "tools/oracle/build.sh"), "locale_check_oracle"],
            cwd=ROOT, env=env, stdout=f, stderr=subprocess.PIPE, text=True,
        )
    if res.returncode != 0:
        print(res.stderr)
        return 1
    count = sum(1 for _ in EXPECTED.open("rb"))
    TMP_TEST.write_text(BLOOD_TEST, encoding="utf-8")
    try:
        res = subprocess.run(
            ["blood", "test", "diag", "-k", "zz locale parity"],
            cwd=ROOT, env=env, text=True, capture_output=True,
        )
        if res.returncode != 0 or "failed=0" not in res.stdout:
            print(res.stdout)
            print(res.stderr)
            if Path("/tmp/locale_bad.txt").exists():
                print(Path("/tmp/locale_bad.txt").read_text())
            return 1
        print(f"MATCH: {count} locale strings match Go's matcher translation index")
        return 0
    finally:
        if TMP_TEST.exists():
            TMP_TEST.unlink()


if __name__ == "__main__":
    raise SystemExit(main())
