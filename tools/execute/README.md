# tsc and the execute tests

Run from the workspace root with the reference checkout and bundled libraries
installed as described in the repository documentation.

```sh
python3 tools/execute/pack.py
tools/execute/build.sh
python3 tools/execute/run.py
python3 tools/execute/compare.py
```

The Go overlay runs the tsctests scenarios and records their inputs, including
ordered edits, changes of command line, timestamps that changed without a text
change, symlinks, and the host settings. It checks that the set of scenario
names exactly matches the four reference directories. The pack contains the
original baseline bytes separately. Only the input record is sent to Blood.

The worker executes each scenario on a fresh memory filesystem. The journal
records writes before any text decoding, including rewrites. The Python driver
compares bytes and writes unified diffs under `out/execute/diff`. A compiler
trap fails that case, saves its stderr beside the diff and starts a new worker.
Use a substring of a baseline path as an optional filter. The exit status is
nonzero on any difference or if nothing matched.

The default build uses thin LTO for the release compiler and a development
build for replay. Use `tools/execute/build.sh --dev` for quick rebuilds of both,
and `--pgo` for both with a profile, as they are published and measured
([build.py](../pgo/build.py)).

The native compiler is `out/execute/tsc`. Keep `loc/` next to it for localized
diagnostics. The native comparison runs both executables with the same working
directory, compares stdout, stderr, status and files, and times alternating
invocations after a warmup. The open-source projects use `--noEmit` and the
comparison checks for changes outside .git and node_modules. The empty project
contains one empty source file with noEmit and skipLibCheck enabled.

## Native watch and mapper checks

Run these separately from the in-memory suite with Node on PATH and the
matching Go compiler in `.ref/bin/tsc-go`.

```sh
mkdir -p out/cli-live
python3 tools/execute/live_mappers.py out/execute/tsc
python3 tools/execute/live_watch.py out/execute/tsc
python3 tools/execute/live_interrupt.py out/execute/tsc
```

The mapper tests create disposable projects and use only the Node scripts
in this directory. They compare status, stdout, stderr, the mapper call
journal and every file, including incremental build info. Watch timestamps
are removed from both transcripts. Use `--mode compile build watch rebuild edits`
and `--cases verbatim dynamic` to select runs. The concurrent mapper
withholds its first response until it receives a second request, then
answers in reverse order. The timeout scenario takes five seconds on each
compiler. The early-exit case can race between Go reporting an exit code
and a closed connection. For a wrong JSON field type, Go can also write
either “cannot unmarshal” or “unable to unmarshal”. The comparison reports
all such differences. Watch edits use separate project roots so events
from setup and unrelated temporary files are less likely to interfere.

The watch test times 32 live edits, checks diagnostics and current outputs
against a fresh Go compile after each edit, then compares all retained files
across the two live runs. A watcher can leave older outputs after a rename
or deletion. Idle CPU is sampled with `ps` at the available resolution.

The interrupt test sends SIGINT and SIGTERM with one compiler worker and
a child blocked during initialization. It checks signal status, both
output streams and the disappearance of the child PID.
