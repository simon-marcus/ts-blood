# How to write a body

`check/` holds the signatures of all of Go's checker, made by `tools/skeleton`. A body that says `base.todo("check: ...")` isn't written
yet: it traps with that text. `check/core/` is the state and is finished. Who writes what is in [PLAN.md](PLAN.md).

1. Pick a function. The line above it says where Go has it. Read Go's, write the body under the same name, in the same order, with the same helpers.
2. Need one that is still a todo? Call it. If a signature is wrong, change it, and its callers; nobody else has to agree.
3. `blood check check` (1.2 s), `blood lint check`, a test in `check/FILE_tests.blood`, commit, `git pull --rebase origin main`, push.

`c` is the checker: everything that changes. `p` is the frozen program: nodes, the binder's symbols, flow, texts. `(c: Checker` instead of
`(mut c: Checker` means that Go's function only reads; if yours has to write, change it to `mut`, up through its callers.

## A simple one

```go
func (c *Checker) getFreshTypeOfLiteralType(t *Type) *Type {
	if t.flags&TypeFlagsFreshable != 0 {
		d := t.AsLiteralType()
		if d.freshType == nil {
			f := c.newLiteralType(t.flags, d.value, t)
			f.symbol = t.symbol
			f.AsLiteralType().freshType = f
			d.freshType = f
		}
		return d.freshType
	}
	return t
}
```
```blood
pub fn Checker.get_fresh_type_of_literal_type(mut c: Checker, p: ast.Program, t: ast.Ty) -> ast.Ty {
    if (c.flags(t) & ast.TF_FRESHABLE) == 0 { return t }
    if c.literal(t).fresh_type.id == 0 {
        let fresh = c.new_literal_type(c.flags(t), c.literal(t).value, t)
        c.set_type_symbol(fresh, c.type_symbol(t))
        c.literals[c.as_literal(fresh)].fresh_type = fresh
        c.literals[c.as_literal(t)].fresh_type = fresh
    }
    c.literal(t).fresh_type
}
```
`t.AsLiteralType()` is `c.literal(t)`, a copy to read. To write, `c.literals[c.as_literal(t)].field = x`. Both trap for another kind of type.

## A recursive one with a list, a closure and a defer

```go
func (c *Checker) mapTypeEx(t *Type, f func(*Type) *Type, noReductions bool) *Type {
	...                                                     // never, and what isn't a union
	var set *temporaryTypeSet
	defer func() { if set != nil { c.releaseTemporaryTypeSet(set) } }()
	for i, s := range types {
		... mapped = c.mapTypeEx(s, f, noReductions) or f(s)
		if mapped != s && !changed {
			changed = true
			set = c.getTemporaryTypeSet()
			mappedTypes = append(set.values[:0], types[:i]...)
		}
		if changed && mapped != nil { mappedTypes = append(mappedTypes, mapped) }
	}
```
```blood
    for i in 0..types.len() {
        let s = types.at(c, i)
        let mapped = if (c.flags(s) & ast.TF_UNION) != 0 { c.map_type_ex(p, s, f, no_reductions) } else { f(mut c, p, s) }
        if mapped != s && !changed {
            changed = true
            mapped_types = types.slice(0, i).to_vec(c)
        }
        if changed && mapped.id != 0 { mapped_types.push(mapped) }
    }
```
`types` is a `Tys`, read by index: it stays valid while `f` makes types. The new list is a local `Vec`, so Go's pool and its `defer` aren't needed.
A caller writes `c.map_type(p, t, { c, p, u => c.get_widened_type(p, u) })`. The closure gets `c` and `p` as parameters and may capture locals.

## One with a defer that matters

```go
	if !c.resolvingExplicitTypeOfSymbol.AddIfAbsent(symbol) { return nil }
	defer c.resolvingExplicitTypeOfSymbol.Delete(symbol)
```
```blood
    if !c.resolving_explicit_type_of_symbol.add_if_absent(id_key(s.id)) { return ast.Ty {} }
    defer c.resolving_explicit_type_of_symbol.remove(id_key(s.id))
```
The rest is in `flow_references.blood`. **Not as in Go:** a `defer` runs at the end of its block, not of the function, and its arguments are
evaluated then. If you change a variable that it uses, keep the old value in a `let`.

## Idioms

| Go | Blood |
|---|---|
| `t == nil`, `return nil` | `t.id == 0`, `ast.Ty {}` |
| `t.flags`, `t.objectFlags \|= X`, `t.symbol` | `c.flags(t)`, `c.set_object_flags(t, c.object_flags(t) \| X)`, `c.type_symbol(t)` |
| `t.Types()`, `t.AsTypeReference().target` | `c.types_of(t)`, `c.target(t)` |
| `symbol.Flags()`, `.Name()`, `.SetParent(x)` | `c.sym_flags(p, s)`, `c.sym_name(p, s)`, `c.set_sym_parent(s, x)`; a set traps for a symbol of the binder, as it is frozen |
| `node.Kind`, `ast.IsFoo(n)`, `n.Parent` | `p.kind(n)`, `p.kind(n) == .Foo`, `p.parent(n)` |
| `n.Expression()`, `n.AsCallExpression().Arguments` | `p.tree.expression(n)`, `p.call_expression_arguments(n)`; `nodes_of(p, list)` makes a `Nodes` |
| `c.valueSymbolLinks.Get(s).resolvedType` | `c.value_symbol_links.get(s.id).resolved_type` (never makes a row) |
| `links.resolvedType = t` | `c.value_symbol_links.rows[c.value_symbol_links.place(s.id)].resolved_type = t` |
| `[]*Type` | `Tys`: a parameter, a result, a field. Build a `Vec<ast.Ty>`, then `c.tys(v)`. `Tys {}` is nil, `c.tys([])` is empty |
| `append(list, x)` once | `c.append_tys(list, x)` (copies) |
| `map[string]*Symbol` | `ast.Table`: `c.table_get(p, table, name)`, `c.new_table()`, `c.table_set(table, name, s)` |
| `"length"`, `name == "x"` | `c.atom(p, "length")`; fixed names are `ast.ATOM_*`; compare atoms with `==`, sort with `c.compare_atoms` |
| `""` against nil | `ast.Atom {}` is no name. The empty text is a name: ask `c.atom_text(p, a).len() == 0` |
| `c.error(n, diagnostics.X, name, c.typeToString(t))` | `let _ = c.error(p, n, diag.X, [.Atom(name), .Text(c.type_to_string(p, t, ast.Node {}))])` |
| `c.resolveName(n, name, meaning, nil, ...)` | `c.resolve_name(p, n, name, meaning, diag.Message.none(), ...)` |
| `keyBuilder` | `let b = KeyBuilder {}`, the same writes in the same order, `b.hash()` |
| `r.isRelatedTo(s, t)`, `r.maybeCount` | `c.relater_is_related_to(p, r, s, t, ...)`, `c.relaters[r.id.to_u64()].maybe_count` |
| `n.inferFromTypes(s, t)`, `b.typeToTypeNode(t)` | `c.infer_from_types(p, n, s, t)`, `c.nb_type_to_type_node(p, b, mut o, t)`, by the same rule |
| a stored function | an enum: `TypeComparer`, `MapperFunction`, `Discriminator`, `DeferredDiagnostic` |

## Traps

- `c.f(p, c.any_type, c.g(p))`, also beside a closure and in a call of a closure, works to any depth if the parameter of `f` says `move`:
  `fn Checker.f(mut c: Checker, p: ast.Program, move t: ast.Ty)`. Handles are `Copy`, so callers write nothing and can go on using their value. Without
  `move` it's refused (`aliased_call_arguments`) as soon as `f` reads `t` after something that may change `c.any_type`, and any call of a closure
  may. That's found over the whole call graph, so it can appear when a body far away is written. Add `move` to the signature of `f`.
- A view (`ts.view_of(c)`, `c.atom_text(p, a)`) can't live across a call that changes `c`. Read by index, or `.to_vec(c)`.
- Don't hold a copy of a record over a call that may change it: Go's `links := ...Get(s)` is a pointer. After the call, read again.
- Closures can't be put in a `let`. Give them to a call, or pass on one that you were given.
- `base.todo("...")` in a `match` arm of a unit function or in a `catch` needs its type: `base.todo<()>("...")`.
- `v.pop()` can fail: `v.pop() ?? x`, or `v.truncate(n)`. `remove_at(mut v, i)` and `insert_at(mut v, i, x)` are Go's `slices.Delete` and `Insert`.
- `use`, `type`, `match`, `in`, `is`, `str`, ... are keywords: `use_`, `t`. A local called `ast`, `diag`, `base` or `syntax` hides the package.
- Flags are `u32`. `ast.SF_*` on a type compiles and is wrong: `flags(t)` goes with `TF_`, `object_flags(t)` with `OF_`, `sym_flags` with `SF_`.
- `base.todo` prints its text only in builds with `--dev` and in tests.
- Go's `for range` over a map has no order. Where the result depends on it Go sorts; do the same.

## Nodes that the checker made

`p.kind(n)` traps for a node that isn't in the program. In a function that can get one, read with `c.read(p).kind(n)`. These can:
the arguments of calls (`get_effective_call_arguments` and what takes its result: arity, applicability, inference, spread, decorators, tagged
templates, JSX) and `check_expression` for `SyntheticExpression`; `access_node` in indexed access; the `reference` of flow analysis (`this.x` for
properties that are set in a constructor, and the access that stands for a binding element) with its keys and matching; the declaration of the
signatures of decorators; `children` in JSX; the entity of the JSX factory. Where Go has a chain of nodes, ask `c.is_made(n)` only to be faster.
The node builder is different: it writes to the `mut o: emit.EmitContext` of its caller, Go's `b.f` and `b.e` in one: `o.overlay.new_union_type(l)`,
`o.add_emit_flags(n, flags)`. It reads with `o.reader(p).kind(n)`.

An `enclosing_declaration` never comes from `o`. It is a node of the program, or a scope that `nb_enter_new_scope` put above one: a Block of
`c.made_nodes` with the names of parameters or type parameters. So accessibility walks up with `c.parent_of(p, n)`, `c.locals_of(p, n)` and
`c.read(p).kind(n)`; `c.resolve_name` takes such a location; `c.program_node(p, n)` is the real declaration below which it hangs.

## Tests

`core/support_tests.blood` has `program_of(["let x = 1"])` (parsed and bound), `checker_of(p)` (before the global types), `identifier(p, 0, "x")` and
`declared(p, 0, "x")`. Compare types and their ids with Go through an overlay on Go's package: `tools/checkbench/compare.sh` shows how.
