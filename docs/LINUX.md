# Linux x86-64

[Linux x86-64](https://github.com/simon-marcus/ts-blood/actions/workflows/linux.yml) runs daily at 06:31 UTC and on demand.
It verifies the pinned Blood 0.0.19 release (x86-64-v3 with FMA), uses Go 1.27.3
and caches the TypeScript checkout, reference binary and Go-generated packs on Linux.
The three jobs run independently. Any mismatch, trap or timeout fails its job.

To reproduce on a case-sensitive filesystem with Blood, Clang 16+, Go and Python 3 installed:

```sh
export BLOOD_THREADS=4 GOMAXPROCS=4
tools/setup.sh
tools/base_oracle/run.sh
python3 tools/incremental_oracle/extract.py
blood test

tools/oracle/build.sh
.ref/bin/oracle cases out/cases.pack
.ref/bin/oracle ast --cases out/ast.pack
.ref/bin/oracle bind --cases out/bind.pack
python3 tools/oracle/check.py
mkdir -p out/checkcases
blood build --release --lto thin checkcases.main -o out/checkcases/worker
tools/checkcases/harness all out/cases.pack -j 4 --timeout 120

python3 tools/execute/pack.py
tools/execute/build.sh
python3 tools/execute/run.py
python3 tools/linux/native.py
```

Each compiler thread reserves 1 GiB of virtual stack. On hosts with strict commit limits,
lower `BLOOD_THREADS` and the harness worker count. The native watch loop uses inotify
to wake up on writes and renames, with a periodic rescan for missed events and new directories.

## Benchmarks

Run [bench](https://github.com/simon-marcus/ts-blood/actions/workflows/bench.yml) manually.
[projects.py](../tools/linux/projects.py) pins public sources for the 11
[ts-rattle targets](https://github.com/pingdotgg/ts-rattle/blob/7816fdbcce30d89ebb68157f62fccedd50874434/bench/run.py)
plus full tRPC. Fresh locked installs skip scripts. These inputs differ from ts-rattle's archived snapshots.

Each project gets identical flags and a warmup per compiler. Exit, stdout and stderr must match Go
through all ten rotating rounds. The summary shows median wall and user seconds, maximum RSS and
a separate user-mode instruction count where perf permits it. Download the `bench` artifact for
raw JSON. Compare compilers within a project, since different jobs run on different machines.
To add a compiler, pass an extra `name=/absolute/path/to/compiler` to
`python3 tools/linux/bench.py trpc` after running `python3 tools/linux/projects.py trpc`.
