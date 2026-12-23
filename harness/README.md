# Parser comparisons

Run from the workspace root with the reference checkout and oracle packs described
in [the oracle guide](../tools/oracle/README.md).

```sh
mkdir -p out/parser
blood build harness.main -o out/parser/harness
out/parser/harness ast out/ast.pack
out/parser/harness ast out/ast.pack bundled:///libs/
```

`harness digest PACK` prints a hash of every parsed tree with all its records. Compare its output before and after a change that must not
change the result: it also sees parents, ids and offsets, which the oracle doesn't have.

The optional substring selects paths or index keys. The runner decodes the file's
parse options and script kind, parses the original bytes, materializes lazy JSDoc,
and compares the rest of the oracle record byte for byte. A failure prints the
first differing field for that file. Totals count files by their first mismatch.
Exit status 1 means differences, 2 means a usage, input, or selection error.

To add another stage, keep the pack buffer alive while using its ranges.
`read_pack` returns ordered entries. `read_field` and `read_value` advance a
byte offset over length-prefixed fields, including binary payloads. Build one
job per entry and pass the vector to `run_jobs` under `std.tasks.PoolTasks`.
Each callback owns a disjoint one-element slice. Emit results afterwards in
index order. Reuse `compare` for field streams and `Dump.walk_tree` for
preorder IDs. See the bind runner for program-level jobs.

## Checker assignment and timing

```sh
python3 -B tools/parserbench/prepare.py
out/parser/go-parser counts out/ast.pack '' >out/parser/go.counts
out/parser/harness counts out/ast.pack >out/parser/blood.counts
cmp out/parser/go.counts out/parser/blood.counts
out/parser/harness ast out/parser/checker.pack checker-0
python3 -B tools/parserbench/run.py
blood profile harness.main --lines --no-checksum --runs 2 --warmup 1 --limit 10 -- bench1 out/parser/checker.pack checker-0
```

The preparation script builds the pinned Go parser and oracle using Go overlays
in `out/parser`. The separate counter comparison covers nodes, text nodes and
identifiers in pack order, including discarded speculation. Counts are taken
before lazy JSDoc materialization.

The benchmark checks matching file, pass, byte and node totals. Each result is
the median of three runs of ten passes. `bench1` parses sequentially and
`bench` uses the default worker pool. Both include source-file construction and
exclude pack decoding, AST serialization and comparison. The two workloads are
all bundled libraries and one independent parse of the compiler's checker.ts
fixture per logical CPU per pass. The latter uses repeated index entries pointing
to the same immutable bytes so a parallel run has enough work. Neither parser
reuses a parsed file. Times vary with system load. Profiling disables the output
checksum because the runner prints elapsed nanoseconds.

## Compiler cases

Build the native worker with trap text enabled. Put the supervisor on PATH
or call it directly from the workspace root.

```sh
mkdir -p out/checkcases
blood build --dev checkcases.main -o out/checkcases/worker
export PATH="$PWD/tools/checkcases:$PATH"
harness check out/cases.pack
harness errors out/cases.pack compiler/2dArrays.ts
harness types out/cases.pack
harness symbols out/cases.pack
harness all out/cases.pack --status >docs/STATUS.md
python3 -B tools/checkcases/test_runner.py
```

`check` runs errors, types and symbols in order. `emit` selects js, map
and sourcemap, and `all` selects both groups. The program runs script and declaration
transforms with the assigned checkers. Unfinished passes trap. A trap applies to all pending
stages of a case. Earlier completed stages keep their own results.

Editor-first cases require the language service. Go's `makeEditorRequests`
visits files in reverse order. In each file it requests signature help at
each call or constructor argument in reverse node order, inlay hints for
the whole file, then hover at each identifier in reverse node order.
These requests use UTF-16 positions and the language service's own traversal
and caches. Direct checker queries cannot reproduce their check order.

The parent reads the pack once, strips expected data, and sends the case
and referenced input records to a persistent worker. Each request is
length-prefixed. Each reply contains the stage name and byte count followed
by the raw baseline. A crash or timeout retires the worker. The next case
starts in a new process. Each process runs on a 1 GiB stack with the same
single-checker setting as the oracle. Set `-j N` to change process count,
`--timeout SECONDS` to change the per-case limit or `--worker PATH` to
compare a different build. A filter is a substring of the suite/name.
A single selected case prints a unified diff. Exit codes are 0 for all
passed, 1 for any difference, trap or timeout, and 2 for usage or input errors.

A worker keeps one frozen library prefix for checking and one for the
compilation of generated declarations. It still
discovers the graph for each case and compares the exact ordered file names
and path keys before reusing a prefix. Project files, extra atoms and pages
are replaced between requests. A partial library hit reloads the whole
program. Projects using replacement libraries or content mappers take the
ordinary loader path.

Before checking, the harness runs the resolver queries used for import
elision and constant inlining. Types and symbols use the same checkers.
Emit starts with fresh checkers except when noEmitOnError requires
checking first. The js baseline includes diagnostics from recompiling
generated declarations on a separate memory filesystem. Full pre- and
post-emit diagnostic reconciliation depends on completed transformers.
To investigate a symbol-only failure behind an earlier type trap, run the
`symbols` stage separately.
