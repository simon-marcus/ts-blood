# TypeScript and module transform comparisons

Run at the project root.

```sh
EMITBENCH_DIR=transform-a tools/emitbench/build.sh
tools/emitbench/modules.sh
tools/emitbench/modules.sh --matrix
```

The default run covers each transformer and one chain per target. The matrix
crosses all 14 target values with the 13 explicit module kinds. Pass individual
variants to rerun them, for example `tools/emitbench/modules.sh chain-2-99 inline`.
Outputs and difference reports go under `out/transform-a/`. Each comparison
checks both emitted bytes and the entire source map. The report lists any
reference panic and counts it as a skip.

The chain runs the TypeScript, module and inlining passes in emitter order.
The numeric suffix is the Go script target followed by the module kind.
The Go program supplies the per-file module format. Legacy decorators and
metadata are enabled. The optional `-helpers` suffix enables helper imports,
relative extension rewriting and JSX preservation. With `@OPTIONS`, as for the
steps in `emit/README.md`, the chain is the whole emitter with JSX, ES
downleveling and use-strict insertion, and the options replace those of the
name: `tools/emitbench/matrix.sh`. Declarations have their own tests.

Both sides bind the input. Name lookups use the binder reference resolver.
For `elision`, `values`, `inline` and `chain-*`, a single-file Go checker
without library or dependency loading records each scalar result, including
the raw IEEE bits for numbers. Blood verifies the operation, source range
and order of every query as well as complete consumption of the answers.
The transforms create their own nodes. These runs do not test the Blood
checker or project-wide resolution.

The isolated `runtime*` and `metadata*` variants instead exercise the
unresolved fallback on both sides. Isolated module passes can encounter
internal import-equals references normally removed by runtime lowering.
Printing metadata before erasure can also reach JSDoc imports the printer
does not support. The chain includes those preceding passes.
