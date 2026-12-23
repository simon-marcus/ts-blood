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
