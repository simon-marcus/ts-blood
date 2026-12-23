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
