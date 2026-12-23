"""Run both native compilers in the same directory with the same inputs."""
from pathlib import Path
import json
import os
import re
import statistics
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[2]
out = root / 'out/execute'
compilers = [(root / '.ref/bin/tsc-go').resolve(), (out / 'tsc').resolve()]
env = dict(os.environ, BLOOD_THREADS='3', GOMAXPROCS='3')


def run(exe, cwd, args):
    return subprocess.run([exe, *args], capture_output=True, env=env, cwd=cwd, timeout=180)


def files(cwd):
    return {str(p.relative_to(cwd)): p.read_bytes() for p in cwd.rglob('*') if p.is_file()}


def compare(name, cwd, args, fixture=None):
    results = []
    for exe in compilers:
        if fixture is not None:
            for p in cwd.rglob('*'):
                if p.is_file():
                    p.unlink()
            for path, text in fixture.items():
                (cwd / path).write_text(text)
        r = run(exe, cwd, args)
        results.append((r.returncode, r.stdout, r.stderr, files(cwd) if fixture is not None else {}))
        for suffix, data in [('stdout', r.stdout), ('stderr', r.stderr)]:
            (out / f'{name}.{exe.name}.{suffix}').write_bytes(data)
    a, b = results
    differences = [key for key in sorted(a[3].keys() | b[3].keys()) if a[3].get(key) != b[3].get(key)]
    print(name, f'exit={a[0]}/{b[0]} stdout={a[1] == b[1]} stderr={a[2] == b[2]}',
          'file differences', differences, flush=True)
    return a == b


def startup(cwd, args):
    samples = {p: [] for p in compilers}
    for i in range(11):
        for exe in compilers[::1 if i % 2 else -1]:
            start = time.perf_counter_ns()
            r = run(exe, cwd, args)
            elapsed = time.perf_counter_ns() - start
            if r.returncode != 0:
                raise RuntimeError((exe, r.returncode, r.stderr[:256], r.stdout[:256]))
            if i:
                samples[exe].append(elapsed / 1e6)
    for exe, data in samples.items():
        r = subprocess.run(['/usr/bin/time', '-l', exe, *args], cwd=cwd, env=env, capture_output=True)
        count = re.search(rb'(\d+)\s+instructions retired', r.stderr)
        print(exe.name, args, f'{statistics.median(data):.3f} ms', int(count[1]) if count else 'n/a', 'instructions')


def main():
    different = 0
    with tempfile.TemporaryDirectory(dir=out.resolve()) as tmp:
        cwd = Path(tmp)
        (cwd / 'tsconfig.json').write_text('{"compilerOptions":{"noEmit":true,"skipLibCheck":true},"files":["empty.ts"]}')
        (cwd / 'empty.ts').touch()
        startup(cwd, ['--version'])
        startup(cwd, [])
        fixture = {'index.ts': 'export const x: number = 42;\n',
                   'tsconfig.json': json.dumps({'compilerOptions': {'skipLibCheck': True, 'outDir': 'dist'}})}
        for key, args in [('simple', []), ('show', ['--showConfig']), ('list', ['--listFilesOnly']),
                          ('decl', ['--sourceMap', '--declaration']), ('help', ['--help']),
                          ('all', ['--all']), ('locale', ['--locale', 'cs', '--version'])]:
            different += not compare(key, cwd, args, fixture)
        different += not compare('init', cwd, ['--init'], {})
        fixture['index.ts'] = 'export const x: number = "bad";\n'
        different += not compare('error', cwd, ['--pretty'], fixture)
        different += not compare('skip', cwd, ['--noEmitOnError'], fixture)
        fixture['index.ts'] = 'import {x} from "./a";\nconsole.log(x);\n'
        fixture['a.ts'] = 'export const x = 1;\n'
        different += not compare('import', cwd, [], fixture)
    for project in sorted((root / 'out/projects').iterdir()):
        if (project / 'tsconfig.json').exists():
            different += not compare(project.name, project, ['--noEmit'])
    return int(bool(different))


if __name__ == '__main__':
    raise SystemExit(main())
