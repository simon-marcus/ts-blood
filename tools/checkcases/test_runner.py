"""Small process-isolation test, independent of native checker readiness."""
import asyncio
from pathlib import Path
import runpy
import tempfile
from types import SimpleNamespace
import unittest

runner = runpy.run_path(str(Path(__file__).with_name("harness")))


class RunnerTests(unittest.TestCase):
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
