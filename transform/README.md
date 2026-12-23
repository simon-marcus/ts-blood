# transform

Go's `internal/transformers`: the passes that turn a program into JavaScript and declarations. How to write a pass is in
[emit/README.md](../emit/README.md). `program/emit_transform.blood` puts them in order.

## Whose nodes and names

Three things make nodes, lists and names, and all of them are `u32` ids:

| Maker | Lives in | Ids |
| --- | --- | --- |
| the parser | the frozen `ast.Program` | from 1 |
| the checker (`this.x` for the flow analysis, JSX factories, JSDoc on request, fake scopes, texts of names) | `Checker.made_nodes`, one per checker | above the program's |
| the transformers **and the node builder** | the `EmitContext` of the file, `c.overlay` | above `0x8000_0000` |

Go hands the emit context to the checker when it makes an `EmitResolver`, so that the node builder's nodes come from the same
factory as the transformer's. Here the context is lent for each call instead: every function of the resolver and the builder that
makes nodes takes `mut o: emit.EmitContext` and writes into it. Nothing is copied, and what comes back is read, changed and printed
like any other node of the context. The three rules:

1. **An answer of the resolver holds nodes of the program or of the context, never of the checker.** The node builder may read
   the checker's nodes (`c.read(p)`), but it builds from their text. A fake scope from the checker may be an
   `enclosing_declaration`, which only the checker looks at.
2. **Names are translated where the two sides meet.** The checker interns in its own table: `c.intern(p, rs.atom_text(p, name))`
   on the way out (`expando_key`), text on the way in (`name_resolvable`). Names of the program are the same on both sides.
3. **The builder's memory belongs to one context.** Go has a new resolver, with a new builder, per context. The checker's
   `resolver_node_builder(p, mut o)` starts builder 2 anew when a context asks that isn't the one it remembers nodes of
   (`node_builder_request`). So declaration diagnostics before the emit, or two files in turn, can't get each other's nodes.
   `typeToString` has a builder of its own, which keeps its nodes in a context that lives as long as the checker.

The ranges are apart on purpose: an id that is read through the wrong overlay traps at once. When both began above the program's
ids, a wrong read was silently another node most of the time.

After its passes a context needs no checker any more. The printer reads the program and the context, so files are printed on
other threads while the checkers go on.
