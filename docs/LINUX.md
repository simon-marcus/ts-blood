# Linux x86-64

[Linux x86-64](https://github.com/simon-marcus/ts-blood/actions/workflows/linux.yml) runs daily at 06:31 UTC and on demand.
It verifies the pinned Blood 0.0.19 release (x86-64-v3 with FMA), uses Go 1.27.3
and caches the TypeScript checkout, reference binary and Go-generated packs on Linux.
The jobs run independently. `baselines` and `execute` run twice, with the ordinary build and `guided`: built with a profile
as below, since other optimisation can bring out a hidden mistake. There [cases.py](../tools/pgo/cases.py) also runs every fourth
of TypeScript's cases through the finished compiler's command line and compares with Go's (all 13,240 take 23 minutes).
The CLI comparison has no known exceptions. For cases that request resolution traces, it runs both compilers with
`--singleThreaded`. Go prints traces in source order, but concurrent lookups can change which file reports a
`package.json` cache hit. Blood uses Go's serial file loading order whenever tracing is on.
Any mismatch, trap or timeout fails its job, except the baseline cases that need an editor's requests (`--known` in the workflow).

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
to wake up on writes and renames, with recursive directory registration and a polling fallback on backend failure.

## Linux CLI checks

Build the native compiler with Blood 0.0.19 and prepare the matching Go
compiler with `tools/setup.sh`. From the repository root run

```sh
mkdir -p out/cli-live
blood build --dev tsc.main -o out/cli-live/tsc
python3 tools/execute/live_watch.py out/cli-live/tsc
python3 tools/execute/live_mappers.py out/cli-live/tsc
python3 tools/execute/live_interrupt.py out/cli-live/tsc
```

The watch test runs 32 changes through each executable, including moves,
atomic saves, bursts, config and node_modules changes. Check that all 32
match fresh Go diagnostics and outputs and the retained output trees agree.
The idle CPU sample should stay at zero. Confirm the Blood process has an
`anon_inode:inotify` descriptor in /proc/PID/fd and blocks in epoll_wait
when idle. Also exercise a low inotify watch quota in an isolated runner
and check that edits still rebuild via the polling fallback. Test moving
a populated directory into the source tree, then editing a nested file.

The mapper test requires Node on PATH. Compare process lifecycle, both
output streams, exit code and build info for compile, build and watch.
Check that no mapper starts in the denied, false, response or config cases.

## The build with a profile

The `bench` and `others` workflows measure the compiler that `python3 tools/pgo/build.py` makes. It builds with counters, lets
that compile four pinned open source projects, and builds again with the counts (`--pgo use`). The training projects are not
among the measured ones; the script refuses a repository that `tools/linux/projects.py` names. They are chosen for variety:
Hono (generic types), Primer (React), Nest (decorators, `--build`, errors) and Svelte (JavaScript with JSDoc). The runs cover
checking and emit with declarations and source maps, 1 and 4 checkers. Dependencies are installed without their scripts, and
nothing of the projects is run.

It needs `llvm-profdata` beside the Clang that Blood uses; on Ubuntu 24.04 that is `/usr/lib/llvm-18/bin` from the package `llvm`.
The script stops if a run writes no counters, if less than half of the functions ran, or if Blood reports a function whose
profile doesn't fit. On GitHub's 4 cores it takes 17 minutes (2 with counters, 2.5 training, 12.5 with the profile), against
2 for an ordinary build. Nearly all of the last step is the linker's thin LTO. The profile isn't kept between commits.

## Benchmarks

Run [bench](https://github.com/simon-marcus/ts-blood/actions/workflows/bench.yml) manually.
[projects.py](../tools/linux/projects.py) pins public sources for the 11
[ts-rattle targets](https://github.com/pingdotgg/ts-rattle/blob/7816fdbcce30d89ebb68157f62fccedd50874434/bench/run.py)
plus full tRPC. Fresh locked installs skip scripts. These inputs differ from ts-rattle's archived snapshots.

Each project gets identical flags and a warmup per compiler. Exit, stdout and stderr must match Go
through all ten rotating rounds. The summary shows median wall and user seconds, maximum RSS and
a separate user-mode instruction count where perf permits it. Download the `bench` artifact for
raw JSON. Compare compilers within a project, since different jobs run on different machines.
The `others` workflow ([others.py](../tools/linux/others.py)) compares with ts-rust, tsrs and `bun check` in
fixed versions. They follow other versions of TypeScript, so it compares places and codes of the errors, not the text.
To add a compiler, pass an extra `name=/absolute/path/to/compiler` to
`python3 tools/linux/bench.py trpc` after running `python3 tools/linux/projects.py trpc`.
