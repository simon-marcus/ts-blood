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
