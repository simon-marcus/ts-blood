# ast

Run `python3 tools/gen/gen_ast.py` from a checkout with `.ref/typescript`.
`Kind` uses Go's spelling without `Kind`. Use `k.value()`, `k.name()` (Go stringer),
`k.is_keyword()`, `FIRST_KEYWORD`. Flags are `u32`, e.g. `NF_OPTIONAL_CHAIN`.

Use snake_case of **kind + field** on Tree and Program. Constructor fields start
with `constructor_declaration_` to disambiguate ConstructorType. Builders are
`new_<kind>` in schema member order, omitting binder fields and kind. Use
`set_<kind>_<field>` while building. For shared fields use `name`, `expression`,
`type_node`, `modifiers`, `symbol`, `flow_node`, etc. A zero handle is absent.

```blood
let t = ast.Tree.new()
let f = t.new_identifier(name)
let args = t.new_list([f], ast.Span { pos: 2, end: 4 }, true)
let call = t.new_call_expression(callee, ast.Node {}, ast.List {}, args, 0)
t.set_parent_in_children(call)
let first = t.list_at(t.call_expression_arguments(call), 0)
let cursor = t.children(call)
loop {
    let child = t.next_child(mut cursor)
    if child.is_none() { break }
    visit(child)
}
```

`for_each_child(n) { child => ... }` stops on true. The cursor survives mutations.
Kind-specific getters assume the right kind. Use `kind(n)` to discriminate first.

`let names = ast.Atoms.new()`, `let name = names.intern("value")`.
`names.lookup(bytes)` returns a zero Atom on a miss. `names.text(name)` borrows
the bytes. `ATOM_THIS`, `ATOM_GLOBAL_ARRAY`, `ATOM_INTERNAL_CALL` etc. are fixed.
The parser doesn't compute subtree facts (Go does it when a transformer asks). For a file that will be emitted, call
`f.tree.aggregate_subtree_facts(f.info.root)` before the freeze, and again after syntax edits. The program traps on a question without them.

Build a file with `File.new(FileRec.new(file_name, path_key, move bytes))`.
Use its `tree`, `atoms`, `symbols`, `flows` and set `info.root`. A file owns its
atom table. `Program.freeze(move files)` needs `std.tasks.Tasks` and consumes
a `Vec<File>` in program order. Use `p.file_of(n)`, `p.atoms.lookup("value")`,
`p.symbols.get(p.locals(n), key)`. Frozen ids start at 1, file indices at 0.

`let o = ast.Overlay.new(p)` supports the same builders. Pass global ids directly.
`let r = ast.Reader.new(p, o)` has the same getters and child cursor for either
origin. Finish a read before changing the overlay, then construct a fresh reader.
`o.intern(p, bytes)` makes names, `r.atom_text(atom)` reads them. The queries of
`Tree` exist on `Reader` too, without the `Atoms` argument (generated).
New nodes carry `NF_SYNTHESIZED`. `o.index_of(n)` numbers them from 1.

Utilities live on `Tree` (also `p.tree`), `FileRec`, and `Symbols`. Use
`text_bytes(n, atoms)` for compound JSX names and JSDoc fragments.
For lazy TypeScript comments after freeze, use one `syntax.parse.LazyJSDoc` per
overlay and read `lazy.get(p, mut o, n)` with a fresh reader.

`o.visit_each_child(p, n) { mut out, role, child => child }` preserves unchanged
nodes. Return a zero Node for elision or a SyntaxList for expansion. Use
`visit_each_child_with_lists` to intercept entire lists, including modifiers.

Build name and declaration indexes in the id space where they will be used.
`t.get_name_table(info, atoms)` and `t.get_declaration_map(root, atoms)` return
caller-owned indexes. Content mapper file references are zero-based file indices.

Run `python3 tools/astbench/verify.py` for Go differential tests on clone fixtures
and `out/ast.pack` inputs. Run `blood run --release astbench.main` to benchmark.
