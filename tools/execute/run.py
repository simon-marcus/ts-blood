"""Compare every byte. A failed worker loses one test, never the rest of the suite."""
import argparse
import collections
import difflib
from pathlib import Path
import struct
import subprocess
import tempfile

root = Path(__file__).resolve().parents[2]
out = root / 'out/execute'


def records(path):
    with path.open('rb') as f:
        assert f.read(4) == b'TSB1'

        def field(size):
            n, = struct.unpack('<I', size)
            data = f.read(n)
            assert len(data) == n
            return data

        while size := f.read(4):
            yield field(size).decode(), field(f.read(4)), field(f.read(4))


def run():
    parser = argparse.ArgumentParser()
    parser.add_argument('filter', nargs='?', default='')
    parser.add_argument('--worker', type=Path, default=out / 'replay')
    args = parser.parse_args()
    stats = collections.defaultdict(collections.Counter)
    failures = 0
    proc = None
    errors = tempfile.TemporaryFile()
    try:
        for name, scenario, expected in records(out / 'scenarios.pack'):
            if args.filter not in name:
                continue
            group = name.split('/')[0]
            if proc is None:
                proc = subprocess.Popen([args.worker], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=errors)
            errors.seek(0)
            errors.truncate()
            proc.stdin.write(struct.pack('<I', len(scenario)) + scenario)
            proc.stdin.flush()
            size = proc.stdout.read(4)
            actual = proc.stdout.read(struct.unpack('<I', size)[0]) if len(size) == 4 else b''
            diff = out / 'diff' / (name + '.diff')
            log = diff.with_suffix('.stderr')
            log.unlink(missing_ok=True)
            if len(size) != 4 or len(actual) != struct.unpack('<I', size)[0]:
                proc.stdin.close()
                status = f'worker {proc.wait()}'
                proc = None
                errors.seek(0)
                log.parent.mkdir(parents=True, exist_ok=True)
                log.write_bytes(errors.read())
            elif expected == actual:
                stats[group]['equal'] += 1
                diff.unlink(missing_ok=True)
                continue
            else:
                status = 'different'
            failures += 1
            stats[group][status] += 1
            print(status, name, flush=True)
            diff.parent.mkdir(parents=True, exist_ok=True)
            diff.write_bytes(b''.join(difflib.diff_bytes(
                difflib.unified_diff, expected.splitlines(True), actual.splitlines(True), b'Go', b'Blood')))
    finally:
        errors.close()
        if proc:
            proc.stdin.close()
            if proc.wait():
                raise RuntimeError('worker failed on shutdown')
    for group, counts in stats.items():
        print(group, dict(counts))
    return int(bool(failures) or not stats)


if __name__ == '__main__':
    raise SystemExit(run())
