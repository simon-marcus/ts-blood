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
build for replay. Use `tools/execute/build.sh --dev` for quick rebuilds of both.

The native compiler is `out/execute/tsc`. Keep `loc/` next to it for localized
diagnostics. The native comparison runs both executables with the same working
directory, compares stdout, stderr, status and files, and times alternating
invocations after a warmup. The open-source projects use `--noEmit` and the
comparison checks for changes outside .git and node_modules. The empty project
contains one empty source file with noEmit and skipLibCheck enabled.
