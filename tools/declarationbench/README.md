# Declaration comparison

Run from the workspace root with the same out/ast.pack and .ref as emitbench.

    bash tools/declarationbench/go.sh
    blood build declarationbench.main -o out/declaration/blood-declaration
    out/declaration/blood-declaration out/ast.pack out/declaration/go.pack verbose

Go loads one file at a time without a library or dependency resolution. The Go
EmitResolver records scalar answers, late alias spans, literal values and
synthetic keyword type kinds. Blood binds the original file and replays
them, checking every operation and source span in sequence, then compares
declaration text and the source map byte for byte. A file needing a complex checker-built
type, diagnostics, or other unsupported answers is counted by reason. This
tests the transformer independently of checker correctness. Times exclude
loading and binding. The Go timer includes checker queries and recording, the
Blood timer includes replay.

For isolated declarations, run the Go command with ISOLATED=1 and append
`isolated` after `verbose` in the Blood command. This excludes JavaScript.
Use the same mode on both sides. The Go command replaces its previous pack.
