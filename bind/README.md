# Binding

Call `bind.bind_file(mut file, bind.Options {})` after parsing, before freeze.
For a worker that binds many files, keep one `let b = bind.Binder.new()` and
call `b.bind_file(mut file, bind.Options {})`. Repeated binding of the same
file is a no-op. The file owns all symbols, tables, flow records and syntax
slots. Only temporary storage stays on the worker. The current Go binder
takes no compiler options.

The binder records private identifiers and patterns with import attributes
in `file.info.numbered_names`. Freeze translates their class symbol IDs and
attribute node IDs. Use `bind.get_symbol_name_for_private_identifier` to
look up a private member in the frozen program. Switch and reduction payloads
are AST nodes outside the syntax walk, so the length of the node arena can
differ from the parser's factory count.

## Resolution

Pass a frozen program and a caller-owned implementation of `bind.Hooks` to
`bind.NameResolver.resolve` or the methods of `bind.ReferenceResolver`.
`bind.Frozen {}` is the implementation without checker state. Give
`NameResolver.globals` a table to search global scripts. The caller supplies
effective target, module and class field settings.

The checker can implement `Hooks` using its own transient symbols and tables.
Use an empty record for symbol zero. `lookup` takes `.None` for direct table
access and `.Some(meaning)` for a filtered lookup, including the global lookup
bit. The `symbol` hook returns `.None` for default handling. For arguments,
provide the checker's own symbol in the resolver or handle `.Arguments`.
`notify` receives the original query and the event. Only the invalid
initializer event can suppress a result. See the probe in resolver_tests.blood.

## Proof

Run from the workspace root after linking the reference and pack directories.

```sh
blood test bind
blood build harness.main -o out/bind/harness
out/bind/harness bind out/bind.pack
out/bind/harness bind-freeze out/bind.pack 'conformance/superInStaticMembers1(target=esnext).ts'
tools/bindbench/run.sh 5
```

The first comparison binds every distinct file and compares the full dump
twice, locally and after merging batches of 32 files. The second freezes one
whole case in program order, including its libraries. The benchmark makes
ten passes. A pass parses every input before starting the timer and then binds
each file once. `THREADS=N` binds on N threads (default 1). A pack of the `ast`
stage does as well, with an optional filter:
`tools/bindbench/run.sh 5 out/parser/checker.pack checker-0`.
