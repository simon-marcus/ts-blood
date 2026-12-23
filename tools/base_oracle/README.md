# Base differential checks

Use the checkout from `tools/setup.sh`, Go 1.27 and Blood 0.0.19. From the repository root run

```sh
tools/base_oracle/run.sh
# On Apple Silicon with Rosetta installed
GOARCH=amd64 tools/base_oracle/run.sh
```

Each invocation builds the Blood driver in a private workspace under `out/`.
The Go driver runs inside the pinned compiler module via a build overlay.
It supplies the same binary inputs to both implementations, checks the
reported architecture, reads every result and waits for the Blood process.
A truncated or extra record, a failed process or any different field fails
the run. Diagnostics go to stderr and per-operation totals to stdout.

- Compare both raw Go `math.Pow` and TypeScript's `Number.Exponentiate` on
  each pair. Compare all 64 bits, including NaN payloads and signed zeros.
  `math_access.blood` exposes private helpers only in the staged copy.
  The separate Log and Log2 cases use positive finite inputs. Exp cases
  cover the interval used by Pow. Rosetta runs Go's non-FMA amd64 branch.
  Blood lacks a CPUID query, so the amd64 port selects non-FMA on macOS and
  FMA elsewhere, assuming the default Linux x86-64 CPU baseline. Custom
  CPU baselines and Go CPU feature overrides can differ.
- Check the pinned jsnum string and Ryu tables, independently generated
  numeric strings, random float bits, and operations on special operands.
  Node is unnecessary for these checks. The numeric reference is Go.
- Compare each Unicode property, encoded rune, JS case mapping and sigma
  context including lone surrogates. Compare decoding at every byte boundary
  of the short inputs. Compare actual line offsets and UTF-16 lengths on
  those inputs and TypeScript testdata files.
- Compare semver acceptance, formatted versions, failure input and overflow
  component, pairwise ordering, range formatting and membership.
- Parse each JSON input in both duplicate-name modes. Compare the public
  error kind and byte offset on rejection. On success compare the ordered
  tree, raw number bits, compact bytes and two indentation styles. At the
  10,000-container limit compare compact bytes separately to avoid quadratic
  indentation. Test invalid UTF-8 quoting independently of parsing.
