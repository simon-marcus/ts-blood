"""Smoke test a real watcher across changes to the input graph and the config."""
import os
from pathlib import Path
import selectors
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[2]
out = root / 'out/execute'


def expect(proc, error):
    data = b''
    deadline = time.monotonic() + 20
    with selectors.DefaultSelector() as sel:
        sel.register(proc.stdout, selectors.EVENT_READ)
        while b'Watching for file changes.' not in data:
            if not sel.select(max(0, deadline - time.monotonic())):
                raise TimeoutError(data)
            chunk = os.read(proc.stdout.fileno(), 65536)
            if not chunk:
                raise RuntimeError((proc.wait(), data))
            data += chunk
    print(data.decode(), end='', flush=True)
    if error not in data:
        raise AssertionError(error)
    # The first status can reach stdout before the backend registers its watches.
    time.sleep(0.5)


def test(exe, cwd):
    config = cwd / 'tsconfig.json'
    config.write_text('{"compilerOptions":{"skipLibCheck":true,"outDir":"dist"}}')
    source = cwd / 'a.ts'
    source.write_text('export const a = 42;')
    with subprocess.Popen([exe, '--watch', '--pretty', 'false', '--preserveWatchOutput'],
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT, cwd=cwd,
                          env=dict(os.environ, BLOOD_THREADS='3', GOMAXPROCS='3')) as proc:
        try:
            expect(proc, b'Found 0 errors')
            assert (cwd / 'dist/a.js').exists()
            source.write_text('export const a: string = 42;')
            expect(proc, b'TS2322')
            source.write_text('export const a = 42;')
            expect(proc, b'Found 0 errors')
            added = cwd / 'b.ts'
            added.write_text('export const b = missing;')
            expect(proc, b'TS2304')
            added.unlink()
            expect(proc, b'Found 0 errors')
            config.write_text('{"compilerOptions":{"skipLibCheck":true,"outDir":"dist","noUnusedLocals":true}}')
            expect(proc, b'Found 0 errors')
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()


if __name__ == '__main__':
    for compiler in [out / 'tsc', root / '.ref/bin/tsc-go']:
        print(compiler.name)
        with tempfile.TemporaryDirectory(dir=out) as tmp:
            test(compiler.resolve(), Path(tmp))
