# emit

What Go has in `internal/printer`: the emit context, the factory for new nodes, the visitor and the printer. Source maps and
output paths are in `emit.sourcemap`. The transformers live in the package `transform`.

| File | What |
| --- | --- |
| `context.blood` | `EmitContext`: the overlay with the new nodes, originals, flags, ranges, comments, environments, generated names |
| `factory.blood` | new nodes with a meaning: names, assignments, calls of helpers, prologues |
| `helpers.blood` | `EmitHelper`: text, name, priority and dependencies of each |
| `visit.blood` | `visit_each_child`, `visit_nodes` and Go's hooks for parameters, bodies and embedded statements |
| `printer/` | `Printer`, its writers, comments, names and source map positions |

## A transformer

A frozen `ast.Program` never changes. New nodes go to `c.overlay`; `c.reader(p)` reads both. A transformer is a struct with
its state and a `visit` that returns the same node to keep it, another to replace it, `NONE` to remove it, or
`c.overlay.new_syntax_list(..)` for many. This one is complete:

    struct NoDebugger { count: u32 = 0 }
    fn NoDebugger.visit(mut tx: NoDebugger, mut c: emit.EmitContext, p: ast.Program, n: ast.Node) -> ast.Node {
        if c.reader(p).is_debugger_statement(n) {
            tx.count += 1
            return c.new_not_emitted_statement(p, n)
        }
        c.visit_each_child(p, n) { mut c, child => tx.visit(mut c, p, child) }
    }

`transform/ts/type_eraser.blood` is a real one, all of Go's typeeraser.go. An update in it, where Go has `UpdateX`:

    let expression = tx.node(mut c, p, r.expression(n))
    c.update(p, c.overlay.new_expression_with_type_arguments(expression, NO_LIST), n)

`c.update(p, new, old)` gives the new node the position and the original of the old one. Unlike Go's `UpdateX` it doesn't look
whether anything changed: where the old node should stay, compare the children first or let `visit_each_child` do it.

- The visitor must be a method of a `mut` struct. A free function that passes itself in a closure is refused (`bad_callback`).
- `p` is a parameter everywhere and not a field of the transformer: a struct with a view in it can't be lent `mut` beside it.
- `let r = c.reader(p)` is a view of the context. Read what you need, then make nodes, then take a new reader.
- Go evaluates arguments from left to right, and so does Blood. The order of temporary names, helpers and hoisted variables
  hangs on it: keep Go's order of calls.
- `r.subtree_facts(n)` is cached for the program only after `file.tree.aggregate_subtree_facts(root)`, before `freeze`. For new
  nodes it is computed each time until `c.overlay.aggregate_subtree_facts(..)`.
- `visit_each_child` opens and closes the variable environments of files, functions and loops. With your own calls of
  `visit_parameters` and `visit_function_body` go in pairs, also if there is no body.
- At the end of a file: `c.add_emit_helper(file, c.read_emit_helpers())`, with the helpers in a `let` first.
- A new source file has the declaration file state and references of its original. Declaration emit sets its own with
  `c.set_declaration_file(file, ..)`.
- One context serves all files of a program or only one; it isn't shared between threads. The printer only reads it, so
  several can print from one context.

## Printing

    let s = emit.printer.Source.new(p, c)
    let printer = emit.printer.Printer.new(emit.printer.Options { remove_comments: true })
    let text = printer.emit_file(s, root)
    let text = printer.emit_file_with_source_map(s, root, mut generator)
    let text = printer.emit(s, node, file_index)       // a part of a file, or emit.printer.NO_FILE

Go: HasGlobalName, which nothing in 7.1.2 sets, is `printer.names.globals`. The text is valid until the next call. All state is reset for each file: use one printer for many files, its buffers stay.
`Printer.new_single_line(options)` is Go's single line writer, for types in messages.

Set `Options.map_source_position` for declaration maps to compose virtual spans with the original source.

Not there:

- The hooks before and after a node, a token or a list. In 7.1.2 only the change tracker of the language service sets them.
- Go panics for a `JSImportDeclaration` and for JSDoc nodes that it is asked to print. So do we. The type eraser removes the
  first; the second are only found in comments.

## Proof

`tools/emitbench/build.sh`, then `tools/emitbench/run.sh [VARIANT..]` prints the 16,700 files of `out/ast.pack` with Go and with
Blood and compares the bytes of text and source map. Output is in `out/printer/`; exit status 1 if anything differs.

| Variant | What |
| --- | --- |
| `plain` `no-comments` `newlines` `jsdoc-style` | parse and print, with different options |
| `synthetic` `single-line` | all positions removed; each statement by the single line writer. Only text |
| `cloned` | the visitor makes a new node for each |
| `erased` | the type eraser |
| `stress` | a transformer without a meaning that uses factory, helpers, environments, flags and names wherever it can |
| `STEP+STEP@OPTION,OPTION` | transformers in this order, like `erase+es-decorator+class-fields@es2015,set` |

Steps are `erase`, `runtime`, `legacy-decorator`, `jsx`, `use-strict`, `module`, `es` (the chain that the target gives) and its parts
`es-decorator`, `class-fields`, `using`, `logical-assignment`, `nullish-coalescing`, `optional-chain`, `optional-catch`,
`object-rest-spread`, `for-await`, `tagged-template`, `async` and `exponentiation`. Options are a target (`es5` to `esnext`), `set` (no
define semantics for fields), `legacy` (decorators), `metadata`, `helpers`, `isolated`, `verbatim`, `commonjs`, `preserve`, `module=`,
`jsx=`, `jsxFactory=`, `jsxFragmentFactory=`, `jsxImportSource=` and `reactNamespace=`. They run with the names that the binder knows
and without a checker; `runtime` knows no values of enum members. Add a step in `transformers.go` and `transformers.blood`.
`OUT=out/mine` keeps programs and output of a worktree apart.

`modules-chain-99-99@OPTIONS` is all that `getScriptTransformers` runs, with a checker in Go for the values of enum members and the
imports to keep. `tools/emitbench/matrix.sh` runs the steps and this chain for all targets, module kinds, JSX modes and factories: 1,397
variants, under an hour. The names still come from the binder there, so what only a checker says about a name (an import of a type used as
a value) needs both compilers on a program: `program/jsx_tests.blood`.

`stress.go` and `stress.blood` do the same step by step. If you change the context or the factory, run it.
Go panics on 30 files with a `JSImportDeclaration`, in all but `erased`. They are counted as skipped.

`out/printer/blood-emit bench out/ast.pack out/printer/go-plain.pack` and `out/printer/go-emit bench out/ast.pack "" 5` measure
the printer alone, on one thread and on parsed files. With a variant of transformers at the end they measure those:
`go-emit bench out/ast.pack "" 5 VARIANT` and `blood-emit bench out/ast.pack GO.pack "" 5 VARIANT`.
