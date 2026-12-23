# Who writes what

2,450 functions, 51,177 lines of Go, in 13 parcels. `cd tools/skeleton && go run . -plan` counts what still has a `base.todo`, tells for each parcel which of
its functions others wait for, with the number of callers, and how many functions of which parcel it calls. `go run . -externals` lists what the checker
calls in other packages and where we have it.

A parcel owns its files: only its writer edits them, except for a signature that turned out wrong, or a body of three lines that someone else needs now.
Changes in `check/core/` are everybody's: small, pushed at once.

## The parcels

Lines are those of `checker.go` unless another file is named. "Needs" is the order of how much is called.

| Parcel | Lines / functions | Files and what of Go is in them | Write first | Needs |
|---|---|---|---|---|
| **1** Names | 3,266 / 164 | `globals` 951-1595, 14381-14588<br>`names` 1596-2277, 14589-14743<br>`aliases` 14744-15445, 16768-16913<br>`modules` 15446-16767<br>`diagnostics` 14261-14380 | `getSymbol` and the resolver of names are written. `resolveEntityName`, `resolveAlias`, `getMembersOfSymbol`, `getExportsOfSymbol`, then `initializeChecker` | 2 for global types; 5, 9 only in messages |
| **2** Types of symbols and nodes | 3,622 / 202 | `symbol_types` 16914-17448, 18582-19310<br>`binding_types` 18189-18581<br>`declared_types` 17449-17559, 17845-17904, 19926-20051, 20257-20339, 24729-25103; evaluator/evaluator.go<br>`signatures` 20052-20256, 20580-20774<br>`type_nodes` 23704-24280, 24556-24728, 25104-25306, 25574-25681 | `getDeclaredTypeOfSymbol`, `getTypeFromTypeNode`, `getTypeOfSymbol` for what has an annotation, `getSignatureFromDeclaration` | 4, 3, 1; 7 and 6 for what has no annotation |
| **3** Members and instantiation | 3,861 / 213 | `members` 19311-19925, 20340-20398, 21426-21527, 21628-22135<br>`properties` 20399-20579, 22136-22757<br>`structured` types.go 1147-1262<br>`instantiation` 21391-21425, 21528-21627, 22758-23703<br>`constraints` 17560-17844, 28531-29333 | `getTypeArguments`, `getPropertyOfType`, `getPropertiesOfType`, `getSignaturesOfType`, `instantiateType`, `getApparentType` | 4, 2 |
| **4** Algebra of types | 4,647 / 300 | `unions` 26656-27782<br>`literal_types` 26296-26655<br>`template_types` 30156-30505<br>`tuples` 24281-24555, 25682-25951<br>`conditional` 25307-25573, 25952-26295<br>`indexed_access` 27783-28530<br>`facts` 30063-30155, 32153-32763<br>`type_order` utilities.go 349-769, 1338-2032 | a third is written. `createArrayType`, `createTupleTypeEx`, `isArrayType`, `getIndexedAccessType`, `getTypeWithFacts`, intersections | 3; 7 for computed names |
| **5** Relations | 4,672 / 185 | `relations` relater.go 1-1340<br>`signature_relations` relater.go 1341-2671<br>`relater` relater.go 2672-3437<br>`structural` relater.go 3438-4549<br>`relater_members` relater.go 4550-5156 | `isTypeRelatedTo`, `isSimpleTypeRelatedTo`, `getParameterCount`, `getTypeAtPosition`; then without errors; the errors last | 4, 3; 12 for texts |
| **6** Inference and calls | 4,508 / 204 | `inference` inference.go 1-959<br>`inferred_types` inference.go 960-1703<br>`calls` 8652-9653<br>`call_errors` 9654-10297<br>`arguments` 31206-31691<br>`functions` 10298-10713, 20775-21390 | `getReturnTypeOfSignature` for annotated ones, `newInferenceContext`, `inferTypes`, `getInferredType`; then `resolveCall` | 5, 3, 4; 8 for contexts |
| **7** Expressions | 4,158 / 188 | `expressions` 7555-8651<br>`operators` 10887-11316, 12565-13426<br>`access` 11317-12564<br>`objects` 13427-14260 | `checkExpression` (the dispatch), literals, identifiers, `getResolvedSymbol`, property access, `isReadonlySymbol` | 4, 9, 3; 6 for calls |
| **8** Context, JSX, iteration | 3,620 / 170 | `contextual` 30506-31205, 31692-32152<br>`jsx` jsx.go<br>`iteration` 6320-6960<br>`references` 29334-30062 | `isContextSensitive`, `getContextualType` and its stack, `getApparentTypeOfContextualType`, `checkIteratedTypeOrElementType` | 4, 5, 3 |
| **9** Flow | 3,061 / 210 | `flow` flow.go 1-1323<br>`flow_references` flow.go 1324-2774<br>`node_facts` utilities.go 1-348, 770-1000, 1040-1337 | `node_facts` (small, everybody needs them), reachability, references and keys, then narrowing | 4; 5 for narrowing by `instanceof` |
| **10** Statements and declarations | 4,676 / 196 | `statements` 2278-2686, 3851-4343, 5964-6246; jsdoc.go<br>`declarations` 2687-3850<br>`classes` 4344-5201, 6247-6319<br>`module_checks` 5202-5963, 6961-7265<br>`unused` 7266-7554, 10714-10886 | `checkSourceFile`, `checkSourceElement`, `checkNodeDeferred`, variables, `checkSignatureDeclaration` | 2, 11, 3; 5 for errors |
| **11** Grammar and pseudo types | 3,566 / 123 | `grammar` grammarchecks.go 1-1186<br>`grammar_members` grammarchecks.go 1187-2271<br>`pseudo_checker` pseudochecker/lookup.go; pseudochecker/checker.go<br>`pseudo_nodes` pseudotypenodebuilder.go | `grammarErrorOnNode`, `checkGrammarModifiers`; no types needed, so it can start at once | 12 for `pseudo_nodes` |
| **12** Node builder | 3,891 / 126 | `node_builder` nodebuilderimpl.go 1-1565; nodebuilderscopes.go<br>`type_builder` nodebuilderimpl.go 1566-2824<br>`type_builder_types` nodebuilderimpl.go 2825-3813<br>`printing` printer.go | `symbolToString`, `typeToTypeNode` for all kinds without reuse, `typeToString` (with the printer of `emit`) | 4, 3, 2, 13 |
| **13** For the emitter and the baselines | 3,629 / 169 | `node_reuse` nodecopy.go; symboltracker.go; nodebuilder.go<br>`emit_resolver` emitresolver.go; emitsupport.go<br>`accessibility` symbolaccessibility.go<br>`locations` 32764-33352<br>`services` services.go; exports.go | `getNodeBuilder`, `isSymbolAccessible`, then `getSymbolAtLocation`, `getTypeOfNode` for the baselines; `emit_resolver` last | 12, 1, 2 |

With ten people, 8, 11 and 13 wait until somebody is done: the stages 1 to 3 don't need them, but for `accessibility`, which then goes to 12.

## What becomes testable, and when

Nothing in the middle has to wait: a body can be written and checked against callees that are todos. It *runs* when what it reaches runs. So everybody writes
first what is in the column "write first", in the order in which these stages need it.

| | Stage | Parcels | Proof |
|---|---|---|---|
| 0 | Types without a program: unions, order, templates, literals | 4: done, but for intersections | `check/*_tests.blood`; `tools/checkbench/compare.sh`: the 57 types of a new checker are Go's |
| 1 | `Checker.new` over `lib.es5.d.ts`: global symbols are merged, global types declared | 1, 2, 3, 4 | for each global: id, flags and members of its declared type, dumped by an overlay on Go as in `checkbench` |
| 2 | All of `lib.*.d.ts` and other declaration files: every type node, base type, instantiation, conditional and mapped type | 2, 3, 4, 5 | the same dump for every type node |
| 3 | Texts: `typeToString`, `symbolToString` | 12, `accessibility`, printer in `emit` | the texts of all types of stage 2, and of the literals and unions of stage 0 |
| 4 | Errors of grammar, unused names, reachability | 10, 11, 9 | the `errors` baselines that have no code between 2000 and 2999 |
| 5 | Expressions without calls, then calls and inference | 7, 8, 9, 6, 5 | baselines `errors` (7,656), sorted by which todo they trap in: the most frequent one is the next to write |
| 6 | `getTypeOfNode`, `getSymbolAtLocation` for each node | `locations`, `services` | baselines `types` and `symbols` (13,379 each) |
| 7 | Declarations, references and decorators for the emitter | 13, `references`, `pseudo_*` | baselines `js` with `.d.ts` |

From stage 4 on a run over all cases gives a list "todo: number of cases that trap there". It should be the only plan that anybody needs. The package
`harness` can make it once `program` creates a checker: a case that traps has to end a process or a task, not the run.

## What has to come from outside

- `program`: `Options` and `Host` of a checker (`core/options.blood`, `core/host.blood`), the assignment of files to checkers.
- `emit`: the printer for texts of types (12). `EmitContext` is there. Transformers and declaration emit call the checker, so they can't be in `emit` itself:
  as in Go they need a package above both.
- `resolve`: Go's `modulespecifiers` for names of modules in printed types (12, 13), and what says which file a specifier means (`Host`).
- `base`: `getSpellingSuggestion` (1).
