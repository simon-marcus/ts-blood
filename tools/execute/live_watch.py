"""Run identical edits on two real watchers. Each cycle has its own cold Go oracle."""
import argparse
import json
import os
from pathlib import Path
import re
import selectors
import shutil
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
GO = ROOT / '.ref/bin/tsc-go'
ENV = dict(os.environ, BLOOD_THREADS='3', GOMAXPROCS='3')
LIB = ''.join(f'interface {k} {{}}\n' for k in
              'Array<T> Boolean Function CallableFunction NewableFunction IArguments Number Object RegExp String'.split())
FLAGS = ['--pretty', 'false']
STATUS = re.compile(rb'(?m)^\d\d:\d\d:\d\d [AP]M - .*?\n\n')
END = b'Watching for file changes.\n\n'


def cycle(proc, timeout=45):
    data = getattr(proc, '_remaining', b'')
    deadline = time.monotonic() + timeout
    with selectors.DefaultSelector() as sel:
        sel.register(proc.stdout, selectors.EVENT_READ)
        while END not in data:
            if not sel.select(max(0, deadline - time.monotonic())):
                raise TimeoutError(data)
            chunk = os.read(proc.stdout.fileno(), 65536)
            if not chunk:
                raise RuntimeError((proc.wait(), data))
            data += chunk
    data, _, proc._remaining = data.partition(END)
    return data + END


def snapshot(path):
    return {str(p.relative_to(path)): p.read_bytes() for p in path.rglob('*') if p.is_file()}


def cpu(proc):
    stamp = subprocess.check_output(['ps', '-o', 'time=', '-p', str(proc.pid)])
    return sum(float(x) * 60**i for i, x in enumerate(reversed(stamp.strip().split(b':'))))


def config(**options):
    return json.dumps(dict(compilerOptions=dict(noLib=True, outDir='dist', rootDir='src',
                                                skipLibCheck=True, **options), include=['src']))


def edits(cwd):
    src = cwd / 'src'
    main = src / 'a.ts'
    clean = 'export const a = 1;'
    error = 'export const a: string = 1;'
    main.write_text(error)
    yield 'change'
    main.write_text(clean)
    yield 'fix'
    added = src / 'b.ts'
    added.write_text('export const b = missing;')
    yield 'create'
    added.rename(src / 'c.ts')
    yield 'rename'
    (src / 'c.ts').unlink()
    yield 'delete'
    nested = src / 'nested'
    nested.mkdir()
    (nested / 'child.ts').write_text('export const child = missing;')
    yield 'mkdir'
    nested.rename(src / 'moved')
    yield 'move directory'
    shutil.rmtree(src / 'moved')
    yield 'rmdir'
    for on in [True, False]:
        (cwd / 'tsconfig.json').write_text(config(removeComments=on))
        yield 'config'
    for i in range(8):
        tmp = src / 'tmp'
        tmp.write_text(error if i % 2 == 0 else clean)
        tmp.replace(main)
        yield 'atomic save'
    main.write_text('import {b} from "pkg"; export const a: number = b;')
    yield 'missing package'
    pkg = cwd / 'node_modules/pkg'
    staged = cwd / 'stage'
    staged.mkdir()
    (staged / 'index.d.ts').write_text('export const b: string;')
    pkg.parent.mkdir(exist_ok=True)
    staged.rename(pkg)
    yield 'install package'
    (pkg / 'index.d.ts').write_text('export const b: number;')
    yield 'change package'
    shutil.rmtree(pkg)
    yield 'remove package'
    main.write_text(clean)
    yield 'remove import'
    for i in range(9):
        for j in range(12):
            tmp = src / 'saving'
            tmp.write_text(f'export const a = {i * 100 + j};')
            tmp.replace(main)
        yield 'burst'


def run(exe, cwd, cold):
    src = cwd / 'src'
    src.mkdir(parents=True)
    (src / 'lib.d.ts').write_text(LIB)
    (src / 'a.ts').write_text('export const a = 1;')
    (cwd / 'tsconfig.json').write_text(config())
    latencies = []
    with tempfile.TemporaryFile() as err, subprocess.Popen(
            [exe, '--watch', '--preserveWatchOutput', *FLAGS], cwd=cwd,
            stdout=subprocess.PIPE, stderr=err, env=ENV) as proc:
        try:
            cycle(proc)
            time.sleep(.5)
            before = cpu(proc)
            time.sleep(2)
            print(exe.name, 'idle CPU seconds in 2s:', cpu(proc)-before, flush=True)
            steps = edits(cwd)
            for i in range(1, 33):
                start = time.monotonic()
                step = next(steps)
                data = cycle(proc)
                received = time.monotonic()
                shutil.copytree(cwd, cold, ignore=shutil.ignore_patterns('dist'))
                expected = subprocess.run([GO, *FLAGS], cwd=cold, env=ENV, capture_output=True, check=False)
                assert expected.returncode in (0, 1, 2) and not expected.stderr, expected
                want = snapshot(cold / 'dist')
                shutil.rmtree(cold)
                while True:
                    if b'File change detected.' not in data:
                        raise AssertionError(data)
                    diagnostics = STATUS.sub(b'', data.split(END)[-2] + END)
                    actual = snapshot(cwd / 'dist')
                    # Watch mode leaves obsolete files on disk, as does tsc-go.
                    # Check every currently emitted file and compare the entire
                    # retained tree between the two live runs below.
                    if diagnostics == expected.stdout and all(actual.get(k) == v for k, v in want.items()):
                        break
                    print('waiting for final state', i, step, data, expected.stdout, actual, want, flush=True)
                    data = cycle(proc)
                    received = time.monotonic()
                latencies.append(1000 * (received - start))
                print(i, step, round(latencies[-1], 1), 'ms', flush=True)
                yield actual
                time.sleep(.12)
            print(exe.name, 'median ms', round(statistics.median(latencies), 1),
                  'max ms', round(max(latencies), 1), flush=True)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
            err.seek(0)
            assert not err.read()


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('exe', type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(dir=ROOT / 'out/cli-live') as tmp:
        base = Path(tmp).resolve()
        result = list(run(args.exe.resolve(), base / 'blood', base / 'cold'))
        reference = list(run(GO, base / 'go', base / 'cold'))
        assert result == reference
        print(len(result), 'live edits matched')
