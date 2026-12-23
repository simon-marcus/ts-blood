# Design

How ts-blood is built, and why. Two engineers designed it independently, and measurements settled where they differed.
[CONVENTIONS.md](CONVENTIONS.md) has the rules for code. When this file and the code disagree, fix one of them in the same commit.

## The idea in five lines

1. Threads parse and bind each file on their own, into flat arrays with file-local ids. No locks.
2. **Freeze:** all files are copied in parallel into one contiguous, read-only `Program`. Ids become global `u32`.
3. Four checkers, each the only owner of its types and caches, read the program and check their share of the files.
4. Go's order of work is kept wherever it can be seen: file order, type creation order, order of diagnostics.
5. Emit writes from the program and an overlay of new nodes. Nothing that was parsed is ever changed.

## Measured, on an M5 Pro with Blood 0.0.19

| Question | Result |
|---|---|
| Walk 5.6M nodes by `u32` index and write a side table | Blood 52-54 ms, Rust with overflow checks 45-50 ms |
| Freeze 4.2M nodes from 64 files (`par_for_chunks_mut`) | 1.1-2.0 ms, plus allocation of the arrays |
| Flat records or an enum with payloads, 2.1M nodes | same speed, 41 MiB or 112 MiB |
| Interning names: local tables and a merge, or a mutex | 4.4 ms or 33.7 ms |
| Relation cache with one 8-byte word per entry, or `Map<u64, u8>` | hits 2.75x, misses 2.1x as fast, half the memory |
| Dense column, 256-slot pages or `Map` for links | the column is fastest in each test, pages save memory |
| Recursion on a 1 GB stack | 2M frames deep on every worker |
| Check a namespace of 30,000 lines | 0.30 s, after an edit 0.03 s |

## Ownership

- `p: Program` is frozen and passed beside `mut c: Checker`. **Never store a view in a struct that is also mutated:** Blood sees a loan
  on the whole struct, and the next `mut` call is refused. Views from `p` may live across `mut c` calls.
- Read a record out (they are `Copy`), then call. Loop over a range by index, and read the element again after each call.
- Lists that are kept are a `Run { at: u32, len: u32 }` into an append-only `Vec` of the checker. Lists that are only worked on are a
  local `Vec`. Nothing in the checker is freed before the end, as in an arena.
- State with a stack discipline (relater, inference context, flow analysis, node builder) is its own struct, passed as another `mut`
  parameter, or a record in a `Vec` of the checker that is named by its id if it must be found again through `c`.
- Stored closures become enums with a payload and a `match`. Closures that are only passed down stay closures.

## Ids

One-field `Copy` structs with a `u32`: `Node`, `Sym`, `Table`, `Flow`, `Atom`, `Ty`, `Sig`, `Mapper`, `List`. **0 is none.** Type ids count up in the
order of creation, as in Go, since that order shows in unions. What a checker or the emitter makes itself gets ids from
the length of the frozen array upwards: one compare tells the two apart, and `p` alone can't read those.

## Syntax tree (package `ast`)

```blood
@derive(Copy)
pub struct NodeRec {            // 16 bytes
    pub kind: Kind              // enum, u16
    pub meta: u16               // reserved. Literal flags need bit 16 and live in u32 slots
    pub flags: u32              // all of Go's NodeFlags
    pub parent: Node
    pub data: u32               // where the slots start, or the Atom of an Identifier
}
pub struct Tree {
    pub nodes: Vec<NodeRec>
    pub spans: Vec<Span>        // pos and end, 8 bytes, apart: checking rarely needs them
    pub aux: Vec<u32>           // subtree facts, or the flow node of an Identifier
    pub slots: Vec<u32>         // children, lists, atoms, symbols, flow nodes of all nodes
}
```

- **The schema decides the slots.** `tools/gen/gen_ast.py` reads upstream's `ast.json` and writes `Kind`, the slots of each kind, typed accessors
  (`p.call_expression_arguments(n)`), builders, the order of children, and what each slot holds: `Node`, `List`, `Atom`, `Sym`, `Table`, `Flow` or a
  number. Traversal, freeze, deep copy and the visitor of the emitter are driven by that table, not by 190 hand-written matches.
- The binder's fields (`symbol`, `localSymbol`, `locals`, `nextContainer`, `flowNode`, ...) are slots too. The binder fills them in the file's own tree
  before the freeze.
- A `List` is an offset into `slots`: `pos, end, count and trailing comma, items...`. Missing (0) and empty differ, as nil and empty do in Go.
- Text of names and literals is an `Atom`. Other text is read from the file by position.
- Nodes made for JavaScript from JSDoc are ordinary nodes of the file with the `Reparsed` flag. JSDoc in TypeScript files is parsed when somebody asks,
  into the nodes of the asking checker.
- New nodes of the emitter and the node builder live in an `Overlay` with the same layout. Its slots can hold ids of the program.
  Code that sees both kinds takes a reader that checks the id.

## Names

`Atom` is an id of a byte string. The compiler's own names (keywords, `prototype`, internal symbol names, names of global types) have fixed atoms, generated.
Each thread interns into its own table; before the freeze the tables are merged in file order, and the freeze translates the atoms. A checker looks in the
program's table first and keeps new names in its own. The order of atoms means nothing: sort by text where Go does.

## Symbols and flow (package `bind`)

- `SymRec`: flags, check flags, name, parent, value declaration, run of declarations, tables of members and exports, export symbol. Frozen.
- A symbol table keeps the order of insertion, like Go's. Entries are `(Atom, Sym)` in one array: up to 16 are searched one after the other, more get an index.
- Each checker merges globals itself, in program order, by cloning into its own transient symbols on the first change.
- `FlowRec` is 16 bytes: flags, node, antecedent, extra. Labels have a run of antecedents.

## Program (package `program`)

- Loading is a parallel walk: read, parse, bind, resolve imports, in one task per file so that it stays in one cache. The list of files is then built
  by a walk in Go's order: which task finished first can't be seen.
- Module resolution asks a cached index of each directory instead of the disk for every candidate, except where a trace or a watch needs the exact probes.
- Libraries are embedded. Later: embedded as finished trees.
- Checker assignment is Go's (`checkerpool.go`), number for number, since it can change messages.

## Checker (package `check`)

- One package: `check/core/` owns the state, `check/*` are the functions. How to write one is in `check/README.md`, who writes what in `check/PLAN.md`.
- `TypeRec`: 24 bytes: flags, object flags, symbol, alias, data, kind. Data is an index into the array for that kind.
- Every function is a method, `c.get_type_of_symbol(p, s)`: `c` is all that changes, `p` the frozen program. What Go does with pointers to a relater, an
  inference context, a flow state or a node builder is done with an id into an array of `c`: what Go stores (a mapper of an inference context, the
  comparison of a running relater) must find them again while they run, and with a `mut` parameter it couldn't.
- Lists are runs, 8 bytes, in append-only arrays of `c`: a list stays valid while types are made. A function that Go stores is an enum.
- Links of nodes and symbols: a paged column per field that is common, a small map for rare ones.
- Relations: one packed table per relation, `source 26 bits | target 26 bits | state | result`, with a map for what doesn't fit. Counts and limits are Go's.
- Keys of caches have the same parts in the same order as Go's, hashed to 128 bits by us: only equality can be seen.
- Mappers are a `Copy` enum in an array. Active mapper caches live as long as in Go, not longer: a longer life changes what is reported.
- Everything recurses as Go does. The program runs on threads with 1 GB of reserved stack (`cmd/tsc/stack.c`). Go's own limits decide
  when TypeScript gives up, never ours.
- `--fast` (last): more checkers, a frozen base of types that all share, and a shared table of relations between them.

## Emit (packages `emit` and `transform`)

First Go's passes in Go's order, over the overlay, until every baseline matches. Then a shortcut: a file whose facts say that only types have to go is printed
straight from the program without making a node.

## Packages

| Package | What | Go |
|---|---|---|
| `base` | paths, files, JSON, numbers, text, semver | tspath, vfs, stringutil, jsnum, semver, json |
| `diag` | messages, diagnostics, writers | diagnostics, diagnosticwriter |
| `ast` | kinds, trees, atoms, symbols, flow records, freeze, utilities | ast |
| `syntax` | scanner, parser, JSDoc | scanner, parser |
| `bind` | binder | binder |
| `options` | command line, tsconfig | tsoptions, core/compileroptions |
| `resolve` | module resolution, package.json, module specifiers | module, packagejson, modulespecifiers |
| `emit` | `EmitContext`, factory, printer, source maps | printer, sourcemap |
| `check` | checker, node builder; uses `bind` for names and `emit` for nodes and texts of types | checker, nodebuilder, evaluator, pseudochecker |
| `transform` | transformers and declaration emit: they ask the checker | transformers |
| `program` | files, checkers, diagnostics, emit of a program | compiler |
| `cli` | `tsc`, `--build`, `--watch`, incremental | execute, cmd/tsc |
| `harness` | runs the oracle's packs against each stage | testrunner, testutil |

## Order of work, and what proves each step

| Step | Proof |
|---|---|
| Scanner and parser | same tree and facts as Go for 16,700 files (`out/ast.pack`) |
| Binder | same symbols and flow graph (`out/bind.pack`) |
| Program, options, resolution | same file lists, options and traces |
| Checker | 7,656 `errors`, 13,379 `types`, 13,379 `symbols` baselines |
| Emit | 12,541 `js` (with declarations), 153 `map`, 160 `sourcemap` baselines |
| `tsc` | baselines of tsc, tsbuild and watch; real projects compared with `tsc` 7.1.2 |
| Speed | the 11 projects of ts-rattle's benchmark, against `tsc`, ts-rust and others, on one machine |

## Native CLI watches

The CLI uses Blood's native inotify and FSEvents primitives. For small
macOS watch sets the executable uses Blood's KqueueSys and Libc directly
to subscribe to EVFILT_VNODE, avoiding FSEvents queue latency. The CLI
owns descriptor cleanup and falls back to FSEvents on descriptor pressure.

## Native CLI content mappers

The CLI creates a mapper session for one command. It retains connections
by package identity and project handles across builds and watch cycles.
An explicit command-line grant and the executable host are both required
to start a process. Replay provides its own in-memory mapper host.

Blood handles spawning, I/O, framing, dispatch, diagnostics and normal
teardown. The executable's stack shim also registers mapper PIDs for
SIGINT and SIGTERM. A single worker can be blocked in either pipe while
the mapper ignores input, so signal cleanup must work without scheduling
another Blood task or taking a lock held by the interrupted worker.
