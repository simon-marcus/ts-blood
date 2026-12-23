# Blood notes

Facts learned while porting packages here. Each has its workaround.

## Identifiers are at most 128 bytes

`[load] rejected syntax_error: expected an unescaped identifier (1 to 128 bytes)`.
`tools/gen/messages.py` uppercases Go's message variable names; 113 of 2247 exceed 128
bytes. Long constants keep the first 118 bytes and add `_` plus 9 hex digits of the
SHA-256 of the full name (uniqueness checked by the generator).

## Baked const tables stay in read-only data

A `const MESSAGES: [MessageInfo; 2248]` with `str` fields compiles into an LLVM
`hidden constant` global (`--emit ir` shows one large `constant <{...}>` in the const
shard), with no startup init loop. `blood check` on the 2247-entry table takes ~0.7 s.

## `mut` params need `mut` at the call site

A `mut out: T` parameter writes through the caller's binding; a call must write
`f(mut out, ...)` (even from another function that itself took `mut out`).

## Method names shadow free functions of the same name

Inside `fn Message.format(...)`, writing `format(x, args)` resolves to a call of the
method (`expected diag.Message, found str`). Qualify the free function as `diag.format(...)`.

## No `@inline` on a function that calls its closure from several places

The check refuses it with `block_expand`. Without `@inline` the closure is lowered as an ordinary stack closure.

## A view of a number, converted in place

`v.get_view(i)` on a `Vec` of numbers followed by `.to_u64()` on the result is refused with `[lower] write_shape`.
Read the element with `v[i]` first.

## Big stacks

Workers have 8 MiB, and the manifest refuses linker flags for the main thread's stack. `docs/experiments/stack` shows the way around:
a C definition of `pthread_attr_setstacksize` for the workers, and a thread of our own for the program. A `@c_fn` that only C calls
must be mentioned in reachable Blood (`if false { let _ = program() }`), or it isn't in the executable.

## No `\f` or `\v` escapes in literals

`'\f'` and `'\v'` are refused with `[load] rejected syntax_error: unknown literal escape`.
Write `0x0C` (`0x0Cu8`) and `0x0B` (`0x0Bu8`) instead.

## `Vec.append_copy` takes `Vec<T>`, not `[T]`

Passing a `[u8]` slice to `std.Vec.append_copy` fails with `expected std.Vec<u8>, found [u8]`.
To copy `[u8]` into an owned `Vec<u8>`, use `std.bytes.Bytes.with_capacity(n)`, `b.push_bytes(slice)`,
and `std.bytes.Bytes.into_vec(move b)`.

## Returning `Option<view T>` from an enum `match`

Calling a helper method with an explicit `from { o }` on an enum payload bound by `match v { .Object(o) => o.get_view(key), ... }`
can fail with `[access] rejected view_escapes` (treating `o` as a local). Omit the redundant `from` clause on single-lender
view accessors or borrow directly from the underlying field (`o.map.get_view(key)`).

## Float method calls need a typed literal

Writing `(1e-6).to_bits()` fails with `untyped_literal` because no slot fixes `f32` vs `f64`.
Suffix the literal: `1e-6f64.to_bits()`.

## Stdlib float formatting, `pow`, `BigInt`, and `OrderedMap`

- `std.json.put_f64` uses `zmij` to write exact shortest round-trip decimal digits into a stack `[u8; 32]`
  buffer with zero heap allocation (using `serde_json` thresholds `16`/`-4` and `.0`); re-laying those digits
  with ECMAScript thresholds (`21`/`-6`, no `.0`) matches Go's `jsnum.Number.String` on 5,010,110/5,010,110
  doubles with 0 mismatches.
- `std.f64.pow` rounds differently from Go even for ordinary inputs such as `9 ** 1.2`. Use
  `base.jsnum.Number.exponentiate`. Go 1.27's arm64 compiler fuses multiply-adds in Log, while
  Blood requires explicit `std.f64.fma`. Go's amd64 Log skips subnormal normalization.
- `std.OrderedMap.insert` keeps an existing key's original position and overwrites its value in place, matching
  Go's `collections.OrderedMap.Set`.

## Workspace members cannot be symlinks or cross-workspace `.Path` deps

`blood` rejects symlinked package directories (`is a symbolic link, and a package path is a real directory inside
the checkout`) and rejects a standalone package referencing a workspace member via `.Path` unless both share a
`workspace.blood`. Standalone oracle drivers can stage a real copy of `base/` under gitignored `out/`.

## Cross-compiling to macOS amd64

On an arm64 Mac, even a main calling `std.os.host_cpu()` can fail to link with
`blood build --target x86_64-apple-darwin` (unsupported relocation with subtraction
expression between shards). Add `--lto full`. Run `GOARCH=amd64 tools/base_oracle/run.sh`
with Rosetta to compare two amd64 executables.

## Repeated access to an enum payload can copy a whole subtree

In a `match v` over a borrowed JSON value, `.Object(o) => { for i in 0..o.len() { ... o.value_view_at(i) ... } }`
copied the object before the loop. Bind `let obj: view Object = o` and use `obj` in the loop.
On 1,000 nested one-key objects this brought marshal allocations down from 2,502,517 to 17.
Use a `view Value` for array elements as well.

## Passing a `view str` to a `str` parameter taints an owned result

A function taking `s: str` and returning an owned `str` (e.g. `std.text.replace_ascii_byte`) is treated as
borrowing a view argument: returning or storing its result gives `view_escapes`. Give read-only string
parameters `view str` in your own helpers, or `.to_owned()` before calling a std function that only declares
`str`. Passing an owned temporary to a `view str` parameter works.

Inline slices are often typed by their slot rather than as views, so `let x: str = s[a..b].to_owned()` can
fail with "no method `.to_owned` on `str`". Keep a small `priv fn own(s: view str) -> str { s.to_owned() }`
and call `own(s[a..b])` when a slice has to become owned.

## Byte-indexed path code must not slice at non-UTF-8 boundaries

`str` slicing traps `utf8_boundary`; Go's byte-indexed algorithms (e.g. `fileName[:normalizedUpTo-1]` to find
a previous slash) can cut inside a multibyte character. Scan bytes with `s.byte(i)` (write a `last_index_byte_before`
helper) instead of slicing, and only slice at ASCII separators or `std.text` character boundaries.

## A tuple containing `view str` fails native emission

Returning `(view str, bool)` compiles through check but native codegen refuses with `passes arguments unlike its
callee's parameters`. Return `Option<view str>` or a small struct with `view str` fields (both work) instead.

## Methods belong to the type's own namespace

Declaring `fn CaseSensitivity.equivalent(...)` in `base.vfs` for a type from `base.path` makes calls fail with
"no method `.equivalent`". Put methods beside their type. Remember method names also shadow free functions of
the same name: qualify the free one as `base.path.remove_trailing_directory_separator(...)` inside a `PathKey`
method that has the same name.

## Layer state rules

- A `shareable service` layer's state parameters must be `Shareable + Portable`: `move state: Shared<Mutex<T>>`
  is accepted, but `view Shared<Mutex<T>>` is refused (`layer_service_mismatch`). For test counters, pass the
  `Shared` with `move` and expose a small companion service from the same layer (`CounterAccess.read(which)`);
  a layer with `..` forwarding can implement only one service, otherwise list every forwarded op explicitly.
- `provide` releases a `move`-passed `Shared<Mutex<...>>` state automatically. A `Shared` created directly in
  a test must end with `std.sync.Shared.release_mutex(move s)` or the test fails `linear_not_consumed`.
- `for x in move xs` consumes `xs` and transfers each item; `for x in xs` borrows, so `move x` inside it is
  refused (`linear_copy`). Nested Vec draining needs `for ys in move v` and `for x in move ys`.

## `str.push_byte` requires proven ASCII; `Bytes.push_byte` does not

`str.push_byte(b)` has `requires b < 128`; hex digits, UTF-8 scramble bytes and lowered bytes need `& 127`
or a branch the checker can see. Build arbitrary bytes in `std.bytes.Bytes` (`push_byte` takes any `u8`) and
`into_vec`/`into_str`. `Bytes.consume(n)` drops a prefix in place (copy_within, no new allocation) for BOMs.

## Case conversion and UTF-16 helpers

`std.text.lower_char`, `upper_char`, `fold_char` implement Unicode simple mappings matching Go's
`unicode.ToLower`/`ToUpper`/`SimpleFold` closely; `std.text.eq_fold` matches `strings.EqualFold`. Go's
`ToFileNameLowerCase` deliberately leaves U+0130 unchanged even though `unicode.ToLower(U+0130)` is `i`, so
special-case it. `std.text.decode_char` returns `Char`; bind `let code: u32 = d.c` to get a `u32`.

## `$` in test literals

`"/dev/file$money.ts"` is an interpolation of `money`; write `$$` for a literal dollar or use a raw string.
## Diagnostic port notes (diag)

- The baked message table is read-only with no startup code: a `const` array with `str`
  fields becomes a constant global in the IR const shard. `blood check` over the 2247
  messages took 0.44–0.68 s. `@budget(max_heap_allocs: 0)` around repeated message
  lookups passes: returning `Message.text`, `key`, `code` does not allocate.
- Structs holding `str` cannot `@derive(Copy)`; a `const` array of such structs can
  still be indexed and its `str` fields returned (the storage is static).
- `region` and `priv` are keywords: name variables `reg` or `private_*`, not `region`/`priv`.
- `let mut` is rejected (even when mutating a struct field): write `let`, fields and locals
  are mutable until borrowed.
- `_ = x` is not a statement. Use the value in an assertion or name an ignored binding
  `_x`.
- `??` on a call that has a `fails` row and returns `Option<T>` keeps the `Option` type:
  the fallback must be `Option<T>` (it only replaces the failure). A function with no
  `fails` row returning `Option<T>` unwraps with `?? T`.
- `v.pop()` has `fails { NotFound }` even after checking `v.len() > 0`; write
  `let _ = v.pop() ?? fallback` or use `v.truncate`.
- `std.bytes.Bytes` has `push_byte`, not `push`; `str` auto-borrows to `[u8]` parameters,
  and `std.bytes.cmp` returns `std.Ordering` directly so it plugs into `sort_by`.
- `Vec.sort_by` closures can capture a read-borrowed sink/files object while sorting an
  owned vector; sort a copied `Vec<Diag>` to avoid borrowing the sink mutably at the same
  time.
- `Map.lookup_str(key)` avoids constructing map keys; `message_by_key` linear scan is
  fine for rare lookups, but parity tests build a `Map<str, Message>` once.
- Tests in `*_tests.blood` run with cwd at the workspace root; `provide { std.sys.Host }`
  inside a `test` block gives `std.sys.Fs` access to `diag/loc/*.json.gz`. Test helpers in
  sibling `*_tests.blood` files share the package namespace (put shared `TestFiles` in
  its own test file).
- An uncalled-to-satisfy test helper can be `priv fn`; `test` bodies infer failures and
  allow `?`, so `provide` + `Fs.read` + `?` is concise.
- Name overloading is not allowed: `Diagnostics.new()` constructor and a diagnostic
  constructor cannot both be `Diagnostics.new`; the latter became `new_diagnostic`.


## Many locks in a layer

`Shared<Mutex<T>>` as a layer's own `let` is released by itself; a `Vec` of locks is not. Use
`Vec<std.sync.CachePadded<std.sync.Mutex<T>>>`, built by a named function, with
`defer close(move shards)` right after the `let`, where `close` calls `shards.drain_with(...)`.
See `base/vfs/cached.blood`.

- `for shard in shards` tries to copy the locks (`not_copyable`): loop over the index.
- A closure given to `Mutex.with` that returns `Option<str>` is refused inside a layer's function
  (`unsupported closure`); the same closure in a named `fn` that takes `view Mutex<T>` is fine.
- Build keys and hash before taking the lock, not inside it.

## Notes from the JSDoc port

- A `[u8]` is compared with a literal by `bytes.eq("x")`; `bytes == "x"` isn't accepted.
- Interpolation is `"$name"` or `"${expr}"`. `"{name}"` is plain text and gives no error.
- A closure that reads `p` can't be passed while a field of `p` is changed. Take the `Vec` out with
  `std.mem.take(mut p.items)`, work on it, and put it back.
- `provide` works only in `main` and `test`. A test helper that freezes a program says `needs { std.tasks.Tasks }`.
- `blood check | head` returns the exit code of `head`. Say `set -o pipefail` before you check and push.

## Notes from the checker's skeleton

- `f(mut c, g(mut c))` and `c.f(c.a, c.g(x))` are fine to any depth, also beside a closure, if the parameters of `f` that are `Copy` say `move`.
  A plain parameter is a borrow: `c.f(c.a)` is refused (`aliased_call_arguments`) if `f`, or anything it calls, may write `c.a` and `f` reads its parameter
  afterwards. A call of a closure that takes `mut c` counts as writing everything. `move` on a `Copy` parameter changes nothing for callers.
- A closure can't be the value of a `let`, but a parameter of closure type can be handed on, also in recursion, and it may capture views and a `mut` local.
- `defer` runs at the end of its **block**, and its arguments are evaluated then, both unlike Go. It may call a method of a `mut` parameter that the
  function goes on using. The value of the function is computed before.
- In the head of `if`, `while` or `for` give a closure in parentheses, `if v.all({ x => x > 0 }) {`: braces after the call are taken for the block.
- A function that never returns has no type of its own. `fn todo<T>(text: str) -> T` that traps works; in a unit arm or a `catch` say `todo<()>("...")`.
- An `impl` of a trait from another package for our own type is fine, and `r.resolve(mut c, p, q)` is then compiled for it without a table.
- `x is .A | .B` in expressions, `.A | .B =>` in `match`; a comma between patterns is a syntax error.
- In a struct literal a field that is moved must come after the fields that still read it.
- `std.os.args()` doesn't have the name of the program: `args[0]` is the first argument.
- Checking 17,000 lines of signatures and core takes 1.2 s, after one edit as long as from nothing.

## Notes from the printer

- A free function that hands itself on in a closure, `visit_children(mut c, n) { mut c, child => walk(mut c, child) }` inside `walk`, builds with
  `[solve] unsupported link: bad_callback`. A method of a `mut` struct that does the same works: `{ mut c, child => tx.visit(mut c, child) }`.
- A struct with a `view` field can't be lent `mut` in a call that also uses its view. Give the viewed value as a parameter of its own.
- `priv fn T.method` is private to the file, plain `fn` to the package.
- `$` in a string needs `$$`, in a byte literal it doesn't: `'$'`.
- Tests print with `dbg(x)`. Packages that only tests need go to `test_deps` in package.blood.
- `Map.get` of a value that isn't `Copy`: `get_view` or `get_cloned`.

## Notes from program

- Blood omits files ending in `_spec.blood` from release builds. Public functions in such a file can appear unbound in a dependent package. Renaming `file_spec.blood` to `file_specs.blood` made both path converters visible.

## Trait method names are global for dot calls

Inside a generic bounded by one trait, `h.method()` is refused as ambiguous if any other trait in the
workspace has an op of that name (`emit.sourcemap.OutputPathsHost.common_source_directory` vs
`specifiers.ModuleSpecifierGenerationHost.common_source_directory`). Qualify `Trait.method(h)` at both
the implementation and the call sites.

## Notes from making the parser and the binder fast

- Without `--lto` nothing is inlined from another package or shard unless it has `@inline`. For small functions that run per token or node that
  attribute was the largest single gain. Whole-program build options, measured on the parser: `--lto thin` 5 % fewer cycles,
  `--pgo generate` / `--pgo use` 6 to 8 %, both together 7 to 9 %; `--release` and `--opt 3` change nothing.
  `xcrun llvm-profdata merge` makes the profile that `--pgo use` wants. For the whole compiler a profile gives much more, see the end.
- A guard with `@inline` that calls a worker without it (`check_js_syntax`, `parse_modifiers`) keeps the usual case, nothing to do, free of a call.
- A `const` table can be filled by a function, `priv const T: [u32; 512] = fill()`: it runs at compile time. The length must be a literal.
- `Vec.view_of_mut()` before a loop of writes checks once instead of at every write whether the memory is shared.
- `std.simd.u8x64` with `bitmask()` becomes good NEON code: 64 bytes per step to find line ends.
- Compare cycles and instructions (`/usr/bin/time -l`), not seconds, when others use the machine: instructions repeat to 0.1 %.
- `priv fn T.method` can't be called with a dot from another file, also not in the same package.
- Tried on the parser without gain: parents set in the builders instead of by `finish_node`, a hash tag in the buckets of `ast.Atoms`, buckets a quarter
  full, and for whole programs libraries queued before the files.

## Notes from the options port

- Mutating through a pattern-bound payload, `if o is .Some(p) { p.x = 1 }` or `match o { .Some(p) => ... }`, writes a copy; build a local copy and assign `o = .Some(p)`, or use a `mut` parameter. `assert o is .Some(p)` does not bind `p` for the next statement — use a `match` or `if` block.
- An `Option<T>` whose `T` contains a linear `std.sync.Shared` is itself linear, even as `.None`. Use `Option<view T>` for optional shared caches, and `release_mutex(move state)` at the owner.
- `let` locals are mutable; `mut` parameters are references and cannot be returned directly (return a clone). Pattern bindings cannot be handed where two arguments alias the same mutable place; clone one side.
- A free function and `T.method` cannot share a name: the method body resolves the bare name to itself. Rename the free helper.
- In strings, `$$` escapes the interpolation dollar (`"$${configDir}"`), and `\"`/`\\` are the escapes for JSON test literals. String slices are owned for method lookup in this grammar (`.clone()` on owned, `.to_owned()` on views).

## No `impl` among functions that call each other (why `blood check check` took 90 s)

The stage "access" solves functions that can all reach each other as one group. For `check` that is a group of 1,600. A group of functions is solved
in parallel, each member again only when something it reads has changed. But if one member is an `impl` (or a `layer`, a `service`, a trait with
default bodies), Blood 0.0.19 gives this up for the whole group and solves all members again, on one core, until nothing changes: 18 rounds, 90 s
instead of 7. One `impl bind.Hooks for Checker`, called by `resolve_name`, was enough.

- In `check/` never call something that needs an `impl` whose methods call the checker again. A closure is fine: `bind.NameResolver.resolve_with` takes
  the hooks as closures, and `resolve`, for everybody else, hands the methods of the trait to it.
- A dot call can do it unseen: `c.lookup(...)` is the method of `impl bind.Hooks for Checker`. Inside the package call `c.hook_lookup(...)`.
- An `impl` for `Checker` that only other packages use costs nothing, and so does one whose methods don't lead back (`Eq`, `Ord`).
- To see whether it has come back: `BLOOD_QUERY_PROFILE=1 blood check check 2>&1 | grep 'access ring'` after an edit. `done` must be equal to `attempts`;
  if it is smaller, a group with an `impl` in it was solved the slow way, and `max` is the size of the largest one.
- Two more things send the group the slow way with 0.0.19, and code can't avoid them: a type error or an ownership error in any of its functions
  (about 93 s and 160 s where a clean check takes 10), so expect a check that finds a mistake in `check/` to take long, and correct all it lists at once.
- Don't run `blood load` in a workspace where you edit `check/`: with its store an edit there took 117 s, without it 10. If you have run it, delete
  that workspace's `.blood`.
- A closure that takes `mut h: H` of a generic type wants `H: std.Storable`, or `h` counts as holding views of everything else it was given.

## Notes from making the parts around the check fast

- `let x = f(y).field`, where `f` returns a view, copies the field with everything below it. So does a `let` of a field
  whose owner changes later. Nothing in the source shows it. Index the owner directly or write `let x: view T`. The
  copies show up under `tools/threadprof/report.py ... --callers blood_retain`.
- `Vec.filled(n, 0)` and `Vec.zeroed_atomic_u64(n)` take zeroed pages from the system and touch none of them;
  `[Atomic.new(0) for _ in 0..n]` writes all of them on one thread.
- The jobs of `fork` and `all` only borrow. To give one something to consume, put it into a `Mutex<Option<T>>`.
  Only `par_for_chunks_mut` hands out disjoint mutable parts of a vector.
- If `blood check` of one package takes minutes although a fresh copy of the tree takes seconds, the incremental store
  is at fault: delete the worktree's `.blood`.
- Blood allocates with `malloc`. What a profile on macOS says about memory doesn't hold for Linux: there most of what
  runs outside the check is page faults, and the exit takes 0.05 to 0.1 ms per MB. `cmd/tsc/stack.c` sets up glibc's
  heaps, since the runtime only does so in a program that has one thread by then.

## Notes from making real projects fast

- Compare instructions, not time, on a machine that others use: they repeat within 1 %, cycles only within 10 %. Take the
  median of several runs, alternating, and against the build of the commit right before: against an older build a change
  that gives 0.2 % once looked like 0.8 %.
- A function that looks twice as expensive as Go's is often only cut differently: Go inlines `checkTypeRelatedToEx` where
  we don't. Compare a group of functions that does the same work, with all they call.
- Before you cache an answer look at what is below the function in the profile. The arity check of overloads took 1.1 %, but
  that was the first resolution of the types it asks for, which a cache doesn't save.
- An answer about types may be kept only if it can't change later. While members or a type's own declaration are being
  resolved, it can: count what is running and keep nothing then (`types_definitely_unrelated`).
- A question answered from memory must leave the same traces as the first time. Go numbers types as they are made, so
  resolving a type earlier, later or not at all shows in the order of unions and in the counts.
- Go's nil slice and empty slice are different answers in places. Look for `!= nil` in the original.
- In tests of the checker a source starts with `export {}`, or its names are globals, which `checker_of` doesn't have.

## Notes on building with a profile

`tools/pgo/build.py` does all of this for `tsc`. On the 12 measured projects it takes 16 to 18 % off the instructions and 11 to 13 % off
the cycles on a Mac, with 1 and with 4 checkers (two profiles of the same training differ by a point); with emit 9 to 16 % and 3 to 9 %.
On Linux x86-64 it gives more: from 1.60 to 1.98 times as fast as Go.

- tsc leaves by `_exit`, which skips the handler that writes the counters, so the file stays empty. On macOS `%c` in
  `LLVM_PROFILE_FILE` keeps the counters in the mapped file. On Linux that needs a build option Blood doesn't pass; there a library
  loaded with `LD_PRELOAD` turns `_exit` into `exit` (`tools/pgo/exit.c`).
- `clang -print-prog-name=llvm-profdata` finds the tool of the same version.
- Blood uses a profile that doesn't fit without failing. It only warns: `pgo: 0 stale fn(s) ..., 2506 live fn(s) unprofiled` is a good
  one. A profile from some commits before had 149 stale functions, among them the hottest. So make it new for each build.
- What it is trained on matters little if it is real code. With Hono, Primer, Nest and Svelte the measured projects gain as much
  (-17.7 %) as with a profile of two of themselves (-17.6 %). TypeScript's own test cases are a bad teacher: they are tiny, so the
  counts are mostly about reading `lib.d.ts`. Alone they give -9.5 %; added to the projects they lower -17.1 to -12.7 %, and
  with a twentieth of the weight they add nothing.
- The profile of `tsc` also serves programs made of the same packages (`checkcases`, `replay`), but some functions come out
  differently there and count as stale: 418 and 990.
