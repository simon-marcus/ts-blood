"""Interrupt the CLI while a child ignores both EOF and initialize."""
import argparse
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import time

from live_mappers import ENV, GO, setup


def run(exe, sig):
    with tempfile.TemporaryDirectory() as tmp:
        cwd = Path(tmp).resolve() / 'project'
        args = setup(cwd, 'hang')
        package = cwd / 'node_modules/example'
        pidfile = package / 'started'
        # Do not keep a failed test's child alive indefinitely.
        (package / 'hang.cjs').write_text('''require('node:fs').writeFileSync('started', String(process.pid));
setTimeout(() => process.exit(1), 15000);
''')
        with subprocess.Popen([exe, *args], cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                              env=dict(ENV, BLOOD_THREADS='1')) as proc:
            deadline = time.monotonic() + 4
            while not pidfile.exists() or not pidfile.stat().st_size:
                if time.monotonic() > deadline:
                    proc.kill()
                    raise TimeoutError('no mapper')
                time.sleep(.01)
            pid = int(pidfile.read_text())
            proc.send_signal(sig)
            stdout, stderr = proc.communicate(timeout=8)
            assert proc.returncode == -sig, (proc.returncode, stdout, stderr)
            for _ in range(100):
                try:
                    os.kill(pid, 0)
                except ProcessLookupError:
                    return proc.returncode, stdout, stderr
                time.sleep(.01)
            raise AssertionError(f'{exe.name} left mapper running after {sig.name}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('exe', type=Path)
    args = parser.parse_args()
    for sig in (signal.SIGINT, signal.SIGTERM):
        expected = run(GO, sig)
        actual = run(args.exe.resolve(), sig)
        assert expected == actual, (expected, actual)
        print(sig.name, 'exit, output and child cleanup matched')
