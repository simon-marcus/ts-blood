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
