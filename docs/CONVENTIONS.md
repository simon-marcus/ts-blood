# Conventions

For everybody who writes code here, people and agents.

## The goal
The same output as Go's `tsc` 7.1.2, byte for byte, and faster than any other type checker. The Go source is in
`.ref/typescript/tsc/internal` (run `tools/setup.sh`). It is the specification: port what it *does*, function by function where that helps
review, but in the data layout of this repo. Don't look at other ports of TypeScript to Blood.

## Code
- Ordinary, checked, idiomatic Blood 0.0.19: read `blood guide`, `blood guide language`, `traps`, `perf`. No `std.Unsafe`, no FFI, unless
  docs/DESIGN.md says so for that place.
- Keep Go's function names in snake_case (`getTypeOfSymbol` -> `get_type_of_symbol`) so that both sides are easy to compare.
  A doc comment says what a reader can't see; add `Go: checker.go getTypeOfSymbol` only if the name differs.
- Source text is `[u8]`: it can hold invalid UTF-8. Positions are byte offsets, `u32`, as in Go.
- Handles are `u32` in a one-field struct (`Node`, `Symbol`, `TypeId`); 0 is none. Copy small records out, don't hold views across `mut` calls.
- A place that isn't ported yet calls `base.todo("package: what")`, which traps with that text. Never return a wrong answer silently.
- No clones in hot code. No `Vec` per object where a range into a shared `Vec` works.
- Order matters: where Go iterates in insertion order, so do we. Where Go sorts, use the same comparison.
- `@overflow(wrap)` only for hashes and where Go's wrapping is meant.

## Checking
- Unit tests in `foo_tests.blood` beside `foo.blood`. Port Go's tests of the same package if there are any.
- Compare with the reference on real data, not only with examples you made up: small Go programs can print Go's answer (keep them in `tools/`, built in
  Go's module as `tools/oracle/build.sh` does). `tsc/testdata` has 13,000 cases.
- **Go's answer is the right one, also where it is less exact or looks wrong.** `9 ** 1.2` is 13.966610165238237 in Go and ...235 in libm: we print
  Go's. A comparison has no tolerance, and counts and reports every difference. If you leave one, say so in the first line of your report:
  never print or write "0 mismatches" about a comparison that forgives some.
- Before you push: `blood check`, `blood lint`, `blood test PACKAGE`.
- A bug in Blood itself: make the smallest example, add it to `docs/blood-notes.md` with the way around, go on. Don't report it upstream yourself.

## Git
- Small commits that build, straight to `main`: `git pull --rebase origin main`, check, `git push origin HEAD:main`. Push often.
- Only touch the files of your task. If you need a change elsewhere, make it small and say so in the commit.
- Every commit message ends with `Co-Authored-By: Claude Code <noreply@anthropic.com>`.

## This repository is public

Nothing about the machine or its owner goes into files or commit messages: no names or contents of private projects, no home directory paths, no
output of tools run on private code. For measurements on real projects use checkouts of open source projects under `out/projects/`.
