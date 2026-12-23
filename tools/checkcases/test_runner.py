"""Checker input coverage and process isolation, independent of native builds."""
import asyncio
from pathlib import Path
import re
import runpy
import tempfile
from types import SimpleNamespace
import unittest

runner = runpy.run_path(str(Path(__file__).with_name("harness")))


class RunnerTests(unittest.TestCase):
    def test_program_supplies_all_checker_fields(self):
        root = Path(__file__).resolve().parents[2]
        for name, receiver in (("Host", "host"), ("HostFile", "file"),
                               ("ResolvedModule", None), ("SpecifierHost", "host"), ("Options", None)):
            with self.subTest(struct=name):
                options = name == "Options"
                core = (root / "check/core" / ("options.blood" if options else "host.blood")).read_text()
                body = core.split("pub struct " + name + " {", 1)[1].split("\n}", 1)[0]
                fields = set(re.findall(r"\bpub\s+(\w+)\s*:", re.sub(r"//.*", "", body)))
                self.assertTrue(fields)
                adapter = {"Options": "check_options", "SpecifierHost": "specifiers"}.get(name, "check")
                source = (root / "program" / (adapter + ".blood")).read_text()
                source = re.sub(r'//.*|"(?:\\.|[^"\\])*"', "", source).split("pub fn Program.create_checkers")[0]
                # Collapse nested literals and match blocks before reading each initializer.
                writes = set()
                if receiver:
                    assignment = r"\b" + receiver + r"\.(\w+)(?:\.id)?\s*(?:=(?!=)|\.(?:push|insert|set)\()"
                    writes.update(re.findall(assignment, source))
                while "{" in source:
                    for literal in re.findall(r"\bcheck\." + name + r"\s*\{([^{}]*)\}", source):
                        writes.update(re.findall(r"\b(\w+)\s*:", literal))
                    outer = re.sub(r"\{[^{}]*\}", "", source)
                    self.assertNotEqual(source, outer)
                    source = outer
                self.assertEqual(sorted(fields - writes), [], f"unfilled check.{name} fields: {sorted(fields - writes)}")

    def test_repeated_units(self):
        source = b"// @target: esnext\r\n// @Filename: a.ts\n\nlet x;\n\n// @filename: a.ts\nlet y;"
        result = runner["repeated_units"](source, "/.src", ["/.src/a.ts", "/.src/a.ts"])
        self.assertEqual(result, b'["let x;\\n", "let y;"]')

    def test_stages_and_restart(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "worker"
            path.write_text("""#!/usr/bin/env python3
import os, sys, time
for cmd in sys.stdin:
    if cmd == 'timeout\\n':
        time.sleep(5)
    print('errors 0', flush=True)
    if cmd == 'trap\\n':
        print('check: name', file=sys.stderr)
        sys.exit(101)
    print('types 0')
    print('done', flush=True)
""")
            path.chmod(0o755)
            args = SimpleNamespace(worker=str(path), jobs=1, timeout=1, progress=False)
            cases = [(cmd, {"errors": b"", "types": b""}, (cmd + "\n").encode(), ())
                     for cmd in ("before", "trap", "after", "timeout", "last")]
            answers = asyncio.run(runner["run"](args, cases))
            self.assertEqual(answers["trap"]["errors"], ("passed", []))
            self.assertEqual(answers["trap"]["types"], ("trapped", ["check: name"]))
            self.assertEqual(answers["timeout"]["errors"][0], "timed out")
            for key in ("before", "after", "last"):
                self.assertEqual(answers[key]["types"], ("passed", []))

    def test_repeated_codes_and_first_different_line(self):
        diff = runner["difference"]
        x = b"file.ts(1,2): error TS2312: message\r\n"
        y = b"error TS2304: message\r\n"
        self.assertEqual(diff("errors", x+x, x+y), ["missing TS2312", "extra TS2304"])
        self.assertEqual(diff("errors", x, x.replace(b"1,2", b"3,4")), ["same codes, different text or position"])
        self.assertEqual(diff("types", b"one\ntwo", b"one\nthree"), ["'two' -> 'three'"])


if __name__ == "__main__":
    unittest.main()
