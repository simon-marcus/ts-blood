"""Capture tsctests in an overlay without writing to the reference checkout."""
import json
import os
from pathlib import Path
import struct
import subprocess
import tempfile

root = Path(__file__).resolve().parents[2]
tsc = (root / '.ref/typescript/tsc').resolve()
src = tsc / 'internal/execute/tsctests'
refs = tsc / 'testdata/baselines/reference'
out = root / 'out/execute'
out.mkdir(parents=True, exist_ok=True)


def hook(source, old, new):
    assert source.count(old) == 1, old
    return source.replace(old, new)


def pack(tmp):
    runner = (src / 'runner.go').read_text()
    runner = hook(runner, 'sys := newTestSys(test, false)', 'sys := newTestSys(test, false)\nrecording := capture(test, sys)')
    runner = hook(runner, 'if do.edit != nil {', 'before := snapshot(sys)\nif do.edit != nil {')
    runner = hook(runner, 'changedPaths :=', 'recording.step(do.caption, commandLineArgs, before, snapshot(sys), do.expectedDiff)\nchangedPaths :=')
    line, = [l for l in runner.splitlines() if 'baseline.Run(' in l]
    runner = hook(runner, line, 'recording.save(t, test, scenario)').replace('"path/filepath"', '')
    (tmp / 'runner.go').write_text(runner)
    (tmp / 'testmain_test.go').write_text('package tsctests\n')
    overlay = tmp / 'overlay.json'
    overlay.write_text(json.dumps({'Replace': {
        str(src / 'runner.go'): str(tmp / 'runner.go'),
        str(src / 'testmain_test.go'): str(tmp / 'testmain_test.go'),
        str(src / 'capture.go'): str(Path(__file__).with_name('capture.go').resolve()),
    }}))
    subprocess.run(['go', 'test', '-p=2', '-parallel=2', '-count=1', '-overlay', overlay,
                    './internal/execute/tsctests'], cwd=tsc, check=True,
                   env=dict(os.environ, SCENARIOS=str(tmp), GOMAXPROCS='2'))
    expected = {p.relative_to(refs) for d in ('tsc', 'tsbuild', 'tscWatch', 'tsbuildWatch')
                for p in (refs / d).rglob('*') if p.is_file()}
    found = {p.relative_to(tmp) for p in tmp.rglob('*.js')}
    if expected != found:
        raise ValueError((len(found), sorted(expected - found), sorted(found - expected)))
    with (tmp / 'data').open('wb') as f:
        f.write(b'TSB1')
        for name in sorted(found):
            for data in (str(name).encode(), (tmp / name).read_bytes(), (refs / name).read_bytes()):
                f.write(struct.pack('<I', len(data)))
                f.write(data)
    (tmp / 'data').replace(out / 'scenarios.pack')
    print(len(found), 'scenarios')


if __name__ == '__main__':
    with tempfile.TemporaryDirectory(dir=out.resolve()) as tmp:
        pack(Path(tmp))
