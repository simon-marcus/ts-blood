# Program

Use `program.load(cfg)` under a `base.vfs.Files` provider and
`std.tasks.PoolTasks`. For disk builds put `base.vfs.Files.Cached` inside
`base.vfs.Files.System`. Pass normalized absolute names, the effective
resolution options and the program flags in `Config`. Keep that config for
diagnostics and emit. The program owns its frozen syntax and resolution data.
The resolver and the discovery queue are released before the freeze.

## Loading and order

The first worker publishes roots, libraries and automatic types. Each resolved
edge schedules its target immediately, even while the same worker is still
resolving other imports of the parent. One outstanding count covers a job
through publication of its last child. Path shards guard minimum depths and
outgoing work for external files. A shorter route can make another JavaScript
edge reachable without reopening the parent. No shard is held across filesystem
access, parsing, resolution, binding or recursively scheduling another edge.

Each parser owns its mutable file and atom table. Workers reuse their binders.
A second pass walks only the graph, in root and edge order. It collects include
reasons, aliases and trace lines, computes postorder and applies the stable
library priority sort. Only then does `ast.Program.freeze` rebase file-local
records. Atom ids follow the earliest file and local atom id. The concurrent
hash table chooses a representative, and prefix sums give it a stable id.

Regenerate the embedded declaration sources with
`python3 tools/program_oracle/libraries.py`. Only `parse_library` turns these
bytes into syntax. The harness can use `inspect` with a library fact cache.
That mode does not retain library trees and cannot feed a checker.

## Consumer interfaces

* `Program.syntax.files[i]`, `Program.graph.files[i]` and
  `Program.assignment.checker[i]` share the same zero-based file index.
  `Graph.by_path` accepts canonical keys, including redirected package paths.
  `Metadata` carries the module and type caches, inclusion reasons, emit and
  skip flags. `Graph.automatic` and `Graph.replacements` are synthetic owners.
* Use `Config.add_project` for each resolved reference and add `ReferenceCheck`
  entries in traversal order, including missing references. Add the referencing
  parent's syntax with `ConfigSyntax.add_child` for nested diagnostics.
* For a content mapper, use `load_with_mapper` with a shareable `MapperHost`.
  The host owns execution and supplies transforms in virtual byte coordinates.
  The default host reports that it cannot start an external process. The
  harness implements the compiler test fixtures in process.
* `before_checking` returns an owning diagnostic sink and separate stage lists.
  Sink file zero means no location. Source handles are one-based. Config handles
  count down from `CONFIG_FILE`. Pass `Sources` for virtual source diagnostics
  and use the display projection for original source locations.
* Implement `CheckGroup.check_group` with one checker per index. Visit the
  supplied ordinals in order and return one vector per ordinal, excluding bind
  errors. `Program.run_checkers` gates the work on syntax, options, globals
  and file flags without changing the FENNEL assignment. The result goes in
  `CheckerDiagnostics.files`. Supply globals before and after checking and
  any declaration diagnostics to `Diagnostics.collect` for command-line gating.
* `Graph.list_files`, `Program.explain_files` and `Graph.trace_resolution`
  append output to a byte buffer. Use `Config.output_options` with the graph
  as the output-path host. `Diagnostics.blocked` contains canonical keys.

See [the oracle instructions](../tools/program_oracle/README.md) for the
snapshot schema, test stages, installed-project comparison and timing boundary.

`Program.check_program` creates checkers for command-line checking and
returns checker diagnostics for `Diagnostics.collect`. For independent
queries, use `Program.create_checkers`, `check_files` and `globals` with
the same worker vector. After checking, the worker for a file is at
`assignment.checker[file]`. The test harness keeps it for type and symbol
queries. Worker diagnostics are copied into the program sink, including
nested chains, related file handles, categories and no-emit flags.
