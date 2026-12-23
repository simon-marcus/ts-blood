"""Compare real mapper processes, including negative authorization cases."""
import argparse
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import time

from live_watch import ENV, FLAGS, GO, LIB, cycle, snapshot

CASES = 'verbatim debug diagnostic invalid-span utf16 directives supplemental fail crash mapping extension options project reserved encoding reject missing invalid-init exit garbage hang dynamic dynamic-bad dynamic-reject concurrent denied response config false unused'.split()


def setup(cwd, case):
    package = cwd / 'node_modules/example'
    package.mkdir(parents=True)
    entry = case if case in ('exit', 'garbage', 'hang') else 'server'
    script = f'{entry}.cjs'
    shutil.copy(Path(__file__).parent / 'mappers' / script, package)
    argv = ['node', script, case] if case != 'missing' else ['ts-mapper-never-installed']
    manifest = dict(name='example', version='1.2.3',
                    typescript=dict(contentMapper=dict(exec=argv, dynamicConfig=case.startswith('dynamic'))))
    (package / 'package.json').write_text(json.dumps(manifest))
    config = dict(compilerOptions=dict(noLib=True, outDir='dist', skipLibCheck=True, composite=True),
                  contentMappers=[dict(package='example', extensions=['.widget'], options={'rules': [{'name': 1}]})])
    (cwd / 'dist').mkdir()
    (cwd / 'lib.d.ts').write_text(LIB)
    (cwd / 'mapper.txt').write_text('1')
    source = cwd / 'a.widget'
    source.write_text('/*😀*/ export const a: string = 42;\n')
    if case == 'concurrent':
        (cwd / 'b.widget').write_text('export const b = 1;\n')
    if case == 'unused':
        source.unlink()
    if case == 'config':
        config['compilerOptions']['runExternalCode'] = True
    (cwd / 'tsconfig.json').write_text(json.dumps(config))
    args = ['--runExternalCode']
    if case in ('denied', 'config'):
        args = []
    if case == 'response':
        (cwd / 'flags').write_text('--runExternalCode')
        args = ['@flags']
    if case == 'false':
        args.append('false')
    return args + FLAGS


def invoke(exe, cwd, case, mode):
    # Install a complete project by rename so late events from writing
    # package.json during setup cannot look like a live manifest edit.
    stage = cwd.with_name('setup')
    args = setup(stage, case)
    if mode in ('edits', 'build-watch'):
        config = stage / 'tsconfig.json'
        settings = json.loads(config.read_text())
        settings['files'] = ['lib.d.ts', 'a.widget']
        config.write_text(json.dumps(settings))
    stage.rename(cwd)
    env = ENV.copy()
    if case == 'debug':
        env['TS_CONTENT_MAPPER_DEBUG'] = '1'
    if mode in ('build', 'rebuild', 'build-watch'):
        args.insert(0, '--build')
    if mode in ('edits', 'build-watch'):
        # Setup includes a new package manifest. Allow its events to reach
        # the filesystem journal before either watcher subscribes.
        time.sleep(.5)
    if mode in ('watch', 'edits', 'build-watch'):
        with tempfile.TemporaryFile() as err, subprocess.Popen(
                [exe, *args, '--watch', '--preserveWatchOutput'], cwd=cwd, stdout=subprocess.PIPE, stderr=err, env=env) as p:
            try:
                try:
                    output = cycle(p)
                except RuntimeError as e:
                    # Command line validation may exit before a watcher starts.
                    if p.returncode is None:
                        raise
                    _, output = e.args[0]
                if mode in ('edits', 'build-watch'):
                    edits = [('mapper.txt', '2')] if case == 'dynamic' else [
                        ('a.widget', 'export const a: number = 1;'),
                        ('a.widget', 'export const a: string = 2;')]
                    for file, content in edits:
                        time.sleep(.6)
                        if file == 'mapper.txt':
                            (cwd / file).write_text(content)
                        else:
                            staged = cwd.parent / 'staged'
                            staged.write_text(content)
                            staged.replace(cwd / file)
                        # Retain every intervening cycle, including earlier
                        # events queued by the operating system. Advance only
                        # once the output actually reflects the requested edit.
                        target = cwd / 'dist/a.d.widget.ts'
                        expected = (b'a = 2;' if file == 'mapper.txt' else
                                    b'a: number;' if 'number' in content else b'a: string;')
                        deadline = time.monotonic() + 90
                        while True:
                            output += cycle(p, timeout=deadline - time.monotonic())
                            if expected in target.read_bytes():
                                break
                            if time.monotonic() >= deadline:
                                raise TimeoutError(output)
            finally:
                p.terminate()
                try:
                    p.wait(timeout=60)
                except subprocess.TimeoutExpired:
                    p.kill()
                    p.wait()
                    raise
            err.seek(0)
            result = (p.returncode, re.sub(rb'(?m)^\d\d:\d\d:\d\d [AP]M - ', b'', output), err.read())
    else:
        p = subprocess.run([exe, *args], cwd=cwd, env=env, capture_output=True, timeout=15)
        result = (p.returncode, p.stdout, p.stderr)
        if mode == 'rebuild':
            rounds = [result]
            for value in ('1', '2'):
                (cwd / 'mapper.txt').write_text(value)
                p = subprocess.run([exe, *args], cwd=cwd, env=env, capture_output=True, timeout=15)
                rounds.append((p.returncode, p.stdout, p.stderr))
            result = tuple(zip(*rounds))
    calls = cwd.parent / 'calls'
    if case in ('denied', 'config', 'response', 'false', 'unused'):
        assert not calls.exists(), (case, exe, calls.read_text())
    files = snapshot(cwd)
    if calls.exists():
        files['../calls'] = calls.read_bytes()
        calls.unlink()
    shutil.rmtree(cwd)
    return (*result, files)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('exe', type=Path)
    parser.add_argument('--mode', nargs='+', default=['compile', 'build', 'watch', 'rebuild', 'edits'])
    parser.add_argument('--cases', nargs='+', default=CASES)
    args = parser.parse_args()
    total = bad = 0
    # Keep the parent outside Go's eligible watch roots. Otherwise
    # activity elsewhere in a deep shared temp folder can trigger a cycle.
    with tempfile.TemporaryDirectory(dir='/tmp') as tmp:
        parent = Path(tmp).resolve()
        if len(parent.parts) < 4:
            parent /= 'work'
            parent.mkdir()
        for mode in args.mode:
            for case in args.cases:
                if mode in ('edits', 'build-watch', 'rebuild') and case not in ('verbatim', 'dynamic'):
                    continue
                cwd = parent / f'project-{total}'
                total += 1
                expected = invoke(GO, cwd, case, mode)
                actual = invoke(args.exe.resolve(), cwd, case, mode)
                if expected == actual:
                    print(mode, case, 'ok', flush=True)
                    continue
                bad += 1
                print(mode, case, 'different', flush=True)
                for key, a, b in zip(['exit', 'stdout', 'stderr'], expected, actual):
                    if a != b:
                        print(key, a, b)
                for path in sorted(expected[3].keys() | actual[3].keys()):
                    a, b = expected[3].get(path), actual[3].get(path)
                    if a != b:
                        print(path, a, b, flush=True)
    print(total-bad, '/', total, 'equal')
    return bool(bad)


if __name__ == '__main__':
    raise SystemExit(main())
