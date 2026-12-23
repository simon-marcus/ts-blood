"""Time both parsers on the same inputs. Build the two binaries with the steps in harness/README.md."""
from pathlib import Path
from statistics import median
import subprocess

root = Path(__file__).resolve().parents[2]
out = root / "out/parser"
programs = [("Blood", out / "harness"), ("Go", out / "go-parser")]
workloads = [
    ("libs", root / "out/ast.pack", "bundled:///libs/"),
    ("checker", out / "checker.pack", "checker.ts"),
]

for label, pack, pattern in workloads:
    expected = None
    for mode in ("bench1", "bench"):
        samples = {name: [] for name, _ in programs}
        for trial in range(3):
            for name, binary in (programs if trial % 2 == 0 else reversed(programs)):
                raw = subprocess.check_output([binary, mode, pack, pattern], text=True)
                print(label, mode, name, raw.strip(), flush=True)
                fields = dict(word.split("=", 1) for word in raw.split())
                size = tuple(int(fields[k]) for k in ("files", "passes", "bytes", "nodes"))
                if expected is None:
                    expected = size
                if size != expected or not all(size):
                    raise ValueError(f"workload mismatch: {size}, expected {expected}")
                samples[name].append(int(fields["ns"]))
        for name, times in samples.items():
            seconds = median(times) * 1e-9
            print(f"median {label} {mode} {name} {size[2]/1e6/seconds:.2f} MB/s "
                  f"{size[3]/seconds:.0f} nodes/s", flush=True)
