# TypeScript test oracle

Run from the repository root with Go 1.27 and Python 3.9+. Run
`tools/setup.sh` first if the pinned TypeScript 7.1.2 checkout is missing.

```sh
tools/oracle/build.sh
.ref/bin/oracle cases out/cases.pack
.ref/bin/oracle ast --cases out/ast.pack
.ref/bin/oracle bind --cases out/bind.pack
python3 -B tools/oracle/check.py
```

For individual files use `oracle scan FILE...`, `oracle ast FILE...` or
`oracle bind FILE...`. They write records to stdout in argument order.
File names become absolute, case-sensitive paths. Extensions select the
script kind (TS for unknown extensions). These commands operate on the
given bytes with default parser settings, without project discovery.

`build.sh` overlays the Go command and runner inside the pinned module.
The temporary overlay disables local baseline cleanup, intercepts
`baseline.Run` and exposes the virtual filesystem. Keep the checkout in
place at runtime. The runner selects configurations, applies skips and
invokes its own baseline producers. Programs run single-threaded, as in
upstream's default test mode. Go runs the tests in parallel. Set
`GOMAXPROCS` to limit concurrency. The exporter holds records in memory
until it can write them in sorted order.

## Measured results

Two complete runs on an 18-core Apple Silicon Mac with Go 1.27.3 produced
byte-identical packs (`cmp`). The build took 5.33 s with cached dependencies.
Each pack has 14,133 cases, comprising 7,474 compiler and 6,659 conformance
configurations from 12,947 test files.

| Pack | Bytes | Distinct files | Run 1 | Run 2 |
| --- | ---: | ---: | ---: | ---: |
| cases | 180,331,629 | 29,591 | 10.853 s | 10.677 s |
| ast | 169,258,947 | 16,700 | 1.075 s | 1.059 s |
| bind | 234,822,349 | 16,700 | 1.018 s | 1.000 s |

The cases pack includes 12,947 originals, 16,422 distinct virtual files,
106 configs and 116 bundled libraries. The other packs share identical
case records and file hashes. Each includes 452,086 program file references,
153 config references and 1,256 additional test unit references.

| Baseline field | Upstream suffix | Present |
| --- | --- | ---: |
| errors | .errors.txt | 7,656 |
| types | .types | 13,379 |
| symbols | .symbols | 13,379 |
| js | .js | 12,541 |
| map | .js.map | 153 |
| sourcemap | .sourcemap.txt | 160 |
| trace | .trace.json | 157 |
| contentmapper | .contentmapper | 45 |

All 47,470 generated baselines matched their references byte for byte.
All 21,978 explicit absences matched too. The comparison lists 86 additional
files in `testdata/baselines/reference/{compiler,conformance}` that the
runner never requests. Each has a current counterpart with
`checkorder=default` in the configuration name. Of those pairs, 81 match.
The older names differ for `contextualOuterTypeParameters` (types, symbols)
and `relationComplexityError` (types, symbols, errors). The pack uses only
what the runner generates.

## Reading a pack

```sh
tools/oracle/readpack.py out/cases.pack                         # list suite/name
tools/oracle/readpack.py out/cases.pack compiler/2dArrays.ts   # list fields and byte sizes
tools/oracle/readpack.py out/cases.pack compiler/2dArrays.ts roots
# ["/.src/2dArrays.ts"]
hash=$(tools/oracle/readpack.py out/cases.pack compiler/2dArrays.ts file 0)
tools/oracle/readpack.py out/cases.pack "$hash" text
```

The optional occurrence number defaults to zero. Extraction writes the exact
payload without an added newline. Use the key `'shared libs'` for the library list.

### Framing and index

Every field is `@field NAME BYTES\nPAYLOAD\n`. The header uses ASCII,
one space between words, decimal byte length and LF. Consume exactly
BYTES raw bytes followed by one LF. A record is a sequence of fields with
no extra separator. Names can repeat. For example, a case record begins with

```text
@field name 11
2dArrays.ts
@field suite 8
compiler
```

A pack starts with a `stage` field (`cases`, `ast` or `bind`), then an
`index` field. Its payload contains sorted lines
`KEY\tOFFSET\tSIZE\n`. Seek to the byte immediately after the index
field's terminating LF plus OFFSET and read SIZE bytes as one record.
Both numbers are decimal. Keys are UTF-8, sorted by bytes.

- `case SUITE/CONFIGURED_NAME` identifies one case in every pack.
- `file HASH` identifies a file record in the same pack. HASH is lowercase
  hex SHA-256 over its framed fields up to and including `text`.
- `shared libs` in cases contains repeated `file` hashes for the bundled
  files available to every case under `bundled:///libs`.

Standalone commands have no index. Each argument produces one `file`
field containing the entire file record described below.

### Case records

All begin with `name` (configured filename with extension) and `suite`.
In the cases pack these are followed by

- `cwd` and `base` (program working directory and config base directory),
  `caseSensitive` (boolean) and `roots` (JSON array in compiler order).
- `options`, the resolved Go compiler options as JSON with tsconfig keys,
  absolute paths, boolean tristates and numeric enums. Unset fields are
  omitted. `compilerOptions` gives the upstream showConfig rendering with
  named enums, relative paths from `base`, and implied options. Keep
  `options` for internal settings such as `noErrorTruncation`. `harness`
  is the JSON HarnessOptions struct with upstream Go field names.
- `original`, the hash of the unmodified test under testdata. Optional
  `config` holds the hash of the tsconfig unit extracted before compilation.
  `inputs` and `others` are JSON arrays of unit names in harness order.
  Repeated `file` hashes in path order give the virtual files, including
  any injected test libraries. `symlinks` is a JSON object mapping absolute
  link names to absolute targets. A cases file record consists of `path`
  and raw `text`. The harness splits test units, strips directives, normalizes
  CRLF to LF and may drop leading blank lines. Use `original` for raw bytes.
- Baselines use the fields in the table above. An `absent` field names a
  kind for which the harness returned NoContent. A kind without either
  field was skipped or inapplicable.

In ast and bind, the remaining fields are optional `config`, repeated
`file` in program order (including loaded libraries), then repeated `other`
for test units outside the program, all containing hashes. Both stages
construct the program for file selection and parse options, skip checking
and emit, and parse each distinct input afresh to avoid cached binding
state. Mapped files use the transformed text. Extra units use their
extension and no forced module detection.

### File dumps

A dump starts with `path`, `parseOptions` (JSON FileName, PathKey and
ExternalModuleIndicatorOptions with JSX and Force), `scriptKind` (Go enum
name) and `text` (raw parser input). The following schemas use a single
space between values. `\n` denotes one LF inside the payload. Everything
after that LF is raw text. Numbers are decimal, booleans are `true` or
`false`, and positions are byte offsets with exclusive ends. Kinds omit
the Go `Kind` prefix. Node, symbol and flow IDs each start at 1 per file.
Zero means no reference.

**Scan** emits `token = kind start end flags\nvalue` through EndOfFile.
It uses ordinary Scan with trivia skipped and clears the value between
tokens. There are no parser-directed rescans.

**AST and bind** start with the same traversal. Bind reads flags after
binding. Nodes are numbered in preorder, JSDoc first, then Go's
VisitEachChild order. Lists have no node number and add no depth.

| Field | Payload |
| --- | --- |
| node | `id depth kind pos end flags\ntext` (root depth 0, text for identifiers, literals and JSDoc text/links) |
| reuse | `depth id` for another visit to the same node |
| list, modifiers | `childDepth pos end hasTrailingComma childCount` immediately before the children |
| diagnostic, jsDiagnostic, jsdocDiagnostic, bindDiagnostic | `code start length messageDepth\nmessage` in order, chained messages below their parent at depth + 1 |

**AST** follows the tree with parse, JS and JSDoc diagnostics and these facts.

| Field | Payload |
| --- | --- |
| languageVariant, isDeclarationFile, identifierCount | Go enum name, boolean, count respectively |
| externalModuleIndicator, commonJSModuleIndicator | node ID (1 for a forced source file) |
| import, augmentation | `node pos end\ntext` |
| ambient | module name |
| reference, typeReference, libReference | `pos end resolutionMode preserve\nfileName` |
| pragma | nested record with `name`, `range` (`pos end kind hasTrailingNewLine`) and sorted `arg` fields (`key pos end\nvalue`) |
| commentDirective, checkJs | `pos end kindNumber` and `pos end enabled` respectively |

**Bind** follows the tree with `symbolCount` from the binder, then the
following fields and any bindDiagnostic records. Tables retain insertion
order. A missing table is nil. IDs follow first discovery, scanning syntax
nodes first and then following queued references in ID order. For flow
nodes, visit the single antecedent before the payload and linked list.

| Field | Payload |
| --- | --- |
| declaration | `node symbol localSymbol` |
| container | `node nextContainer` |
| table | `kind owner entryCount` (locals/globalExports own a node ID, exports/members a symbol ID) |
| entry | `symbol\nkey` repeated entryCount times immediately after table |
| pattern | `symbol starIndex\ntext` |
| symbol | `id flags parentSymbol exportSymbol valueDeclaration constEnumOnly declarationIDs...\nname` |
| flowRoot | `node role flow` for each non-nil node, end, fallthrough or return flow |
| flow | `id flags antecedent node nodeID antecedentIDs...` for ordinary nodes and labels |
| flow | `id flags antecedent switch switchNode clauseStart clauseEnd` for switch clauses |
| flow | `id flags antecedent reduce targetFlow temporaryAntecedentIDs...` for reduced labels |
| extraNode | `id kind pos end flags` for any referenced node outside the syntax traversal |

Two internal symbol names embed process-wide IDs. In both keys and names
the exporter replaces them with file-local references. After the raw byte
0xFE, `#N@#name` uses the containing class symbol ID and
`"pattern"pattern@N` uses the module attributes node ID. All other name
bytes are unchanged.
