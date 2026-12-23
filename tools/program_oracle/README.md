# Program snapshots

From the repository root, with the pinned .ref checkout and Go 1.27, run

```sh
tools/program_oracle/build.sh
out/program/oracle program out/program/program.pack
```

The binary overlays the same compiler and conformance runner as tools/oracle.
Keep its working tree available. The pack uses the same framed index and
case keys as cases.pack. No source files in the reference tree are written.

Each record starts with name, suite, checker counts (test mode and ordinary
compiler mode), and common directory. For each source file in program order
it records file, facts (the two checker indices, default library, external,
emit, skip checking, then path key), and all reasons in discovery order.
Reasons use the numeric kind, default-lib flag and index, then reference
index, synthetic kind and source key for reference edges. Automatic types
carry the name and package ID. The second checker assignment uses the
compiler policy without the runner's forced single-thread override. The
overlay extracts the assignment code before checker creation.

Module and type caches include synthetic owners and unresolved entries.
Only unordered maps are sorted, by framed record bytes. Config, syntactic,
program, options, bind and per-file include diagnostics contain location,
message, optional source, chains and related information. Checker global
and semantic diagnostics are outside this snapshot.

Compare using the compiler's own loader and the test runner's trace formatting.

```sh
blood build harness.main -o out/program/harness
out/program/harness program out/cases.pack out/program/program.pack
```

Append a substring to select a case. A difference exits 1 and reports the
first differing field for each record. The graph comparison caches immutable
library weights and reference edges after parsing and binding the bundled
inputs once. It checks that those inputs have no diagnostics or other
dependencies. Production program.load always freezes complete library trees.

## Installed projects

```sh
python3 tools/program_oracle/bench.py --find DIRECTORY
python3 tools/program_oracle/bench.py DIRECTORY/{project-a,project-b}/tsconfig.json
```

The overlay reads each config with Go and saves normalized roots and options
in out/program/project-N.input and a snapshot in the adjacent .expected file.
The disk stage reads directly from the OS and includes every library tree.
Each timed run checks the entire dump, outside the timed region. The Blood
timer starts with normalized options and stops after binding, freezing and
assigning checkers. Go runs with --noCheck --noEmit --incremental false
--extendedDiagnostics to avoid writing build info. Use Program time where
available, otherwise sum Parse and Bind from the pinned compiler. The script
reports medians of five runs for one and all hardware threads. Project paths,
options and resolution records stay in the ignored output directory.

## Mapper snapshots

```sh
out/program/oracle mapper out/program/mapper.pack
out/program/harness mapper out/cases.pack out/program/mapper.pack
```

This separate stage tests all 45 contentmapper baselines. It feeds the raw Go
checker output for mapped files into the Blood semantic diagnostic interface.
There are eight raw inputs, each a file, virtual range, message key and arguments.
The fixture exporter fails on unrepresentable diagnostics. No rendered text,
mapped ranges, program diagnostics or expected bytes enter that interface.
Blood supplies transformations and failures, directives, filtering, aliases,
projection, context formatting and byte comparison. This is a test of the
program and diagnostic writer. The checker itself is outside this proof.
The program stage never invokes a Go checker to populate the snapshot.

The disk command also supports `list PREFIX` and `explain PREFIX`. For example,
after benchmarking the first project, compare these commands from the
repository root. The Go invocation uses the project's directory for relative
file names, matching the directory recorded in the input header.

```sh
tsc="$PWD/.ref/bin/tsc-go"
out/program/harness explain out/program/project-0 >out/program/explain.actual
(cd DIRECTORY/project-a && "$tsc" --noCheck --noEmit --incremental false --listFilesOnly --explainFiles) >out/program/explain.expected
cmp out/program/explain.expected out/program/explain.actual
```

Use `list` and omit `--explainFiles` for the plain listing. The benchmark
also records freeze time separately inside the total program time.

## Pending options integration

Until the options package is on the same branch, the standalone harness reads
the normalized options from cases.pack. It lacks the converter's diagnostics
in six deprecatedCompilerOptions and two typingsLookup cases. Those records
are compared and counted as differences. To run the complete comparison with
a separate options checkout, use

```sh
python3 tools/program_oracle/with_options.py /path/to/checkout/options
for n in 1 18; do
    BLOOD_THREADS=$n out/program/with-options program out/cases.pack out/program/program.pack
    BLOOD_THREADS=$n out/program/with-options mapper out/cases.pack out/program/mapper.pack
done
```

The script builds a copy under out/program, and leaves both source trees
untouched. The two patches contain the complete pending changes. The harness
adapter converts the original JSONC tree before moving it into the program's
syntax index. The options fix moves one diagnostic past array recovery to match
Go's early return in convertConfigFileToObject. If a top-level array contains
an object, Go returns the conversion of that object and drops the previously
constructed root error. No case names or expected fields are used at runtime.
The script reports patches already present and fails if a patch doesn't apply.
Once options lands, apply the outstanding patches to the source tree and retire
the temporary build helper. The same harness executable supports the disk
comparison, list and explain commands above.

In a worktree with a shared output directory, use `--out out/my-run` and
`--harness out/my-run/harness` to isolate snapshots and binaries. The script
resolves config paths through the checkout symlink before invoking either
compiler. A diagnostic exit from tsc is timed only if it reported the required
stages. The snapshot comparison still includes the diagnostics.

For standalone resolution measurements, build `resolve_probe.main` and pass
`bench DIRECTORY IMPORTS OPTIONS cached` to use the same filesystem cache as
the disk harness. The last argument also accepts `1` for the directory index
and `0` for direct filesystem probes. Use `batch` in place of `bench` to
compare full resolution records. The temporary options build also accepts
`--out DIRECTORY` for a separate copy of the harness.

The paired probe builds Go through an overlay on the pinned reference.
Use one tab-separated line per import with the specifier, absolute containing
file and mode (`esm`, `cjs` or `none`). The Blood options file is the
compiler options object for the same config. Keep those inputs under `out`.

```sh
dest=out/my-run
tools/resolve_probe/build.sh "$dest"
name=excalidraw
root=$(cd "out/projects/$name" && pwd -P)
list="out/resolve/$name.list"
opts="out/resolve/$name.options.json"
"$dest/go-resolve" batch "$root/tsconfig.json" <"$list" >"$dest/go.out"
"$dest/probe" batch "$root" "$list" "$opts" cached >"$dest/blood.out"
cmp "$dest/go.out" "$dest/blood.out"
GOMAXPROCS=1 "$dest/go-resolve" bench "$root/tsconfig.json" <"$list"
BLOOD_THREADS=1 "$dest/probe" bench "$root" "$list" "$opts" cached
```

Both timers include splitting each line and resolving its import. Input
loading, option parsing and resolver construction are outside the timer.
The checksum in bench mode only guards against skipping work. Compare
batch output for paths, extensions and package identities.
