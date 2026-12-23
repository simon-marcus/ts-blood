"""Exercise the actual Linux file system and watch descriptors of the release CLI."""
import os
from pathlib import Path
import select
import subprocess
import tempfile
import time

GO = Path(".ref/bin/tsc-go").resolve()
BLOOD = Path("out/execute/tsc").resolve()


def compare(cwd, *flags):
    def run(exe):
        p = subprocess.run([exe, "--pretty", "false", *flags], cwd=cwd, capture_output=True, timeout=60)
        return p.returncode, p.stdout, p.stderr

    expected = run(GO)
    actual = run(BLOOD)
    if actual != expected or expected[0] not in (0, 1, 2):
        print(flags, "different", expected, actual)
        return False
    print(flags, "equal", expected[0], len(expected[1]), "bytes")
    return True


def watch(cwd, exe):
    p = subprocess.Popen([exe, "--watch", "--pretty", "false", "--preserveWatchOutput"],
                         cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)

    def expect(count):
        message = f"Found {count} error{'s' if count != 1 else ''}. Watching for file changes.".encode()
        end = time.monotonic() + 30
        data = b""
        while message not in data:
            if not select.select([p.stdout], [], [], max(0, end - time.monotonic()))[0]:
                raise TimeoutError((exe, data))
            part = os.read(p.stdout.fileno(), 65536)
            if not part:
                raise RuntimeError((exe, p.poll(), data))
            data += part
        print(exe.name, message.decode(), flush=True)

    try:
        expect(0)
        if exe == BLOOD:
            proc = Path(f"/proc/{p.pid}")
            for _ in range(100):
                if any("inotify wd:" in f.read_text() for f in (proc / "fdinfo").iterdir()):
                    break
                time.sleep(0.02)
            else:
                raise RuntimeError("no active inotify watch")
            print([s for s in (proc / "status").read_text().splitlines()
                   if s.startswith(("VmSize:", "VmRSS:", "Threads:"))])
        replacement = cwd / "save.tmp"
        replacement.write_text('const x: number = "wrong";')
        replacement.replace(cwd / "main.ts")
        expect(1)
        (cwd / "main.ts").write_text("const x: number = 1;")
        expect(0)
        (cwd / "new.ts").write_text("const y: string = 2;")
        expect(1)
        (cwd / "new.ts").unlink()
        expect(0)
    finally:
        p.kill()
        p.wait()


with tempfile.TemporaryDirectory() as temp:
    root = Path(temp)
    (root / "tsconfig.json").write_text('{"compilerOptions":{"noEmit":true,"skipLibCheck":true}}')
    for file in ("z.ts", "B.ts", "a.ts", "b.ts"):
        (root / file).write_text("export {};")
    matches = compare(root, "--showConfig")
    matches &= compare(root, "--listFilesOnly")
    (root / "main.ts").write_text('import "./Z";')
    matches &= compare(root)
    (root / "b.ts").unlink()
    matches &= compare(root)
    for compiler in (GO, BLOOD):
        (root / "main.ts").write_text("const x: number = 1;")
        watch(root, compiler)
    if not matches:
        raise SystemExit(1)
