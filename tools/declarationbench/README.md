# Declaration comparison

Run from the workspace root with the same out/ast.pack and .ref as emitbench.

    bash tools/declarationbench/go.sh
    blood build declarationbench.main -o out/declaration/blood-declaration
    out/declaration/blood-declaration out/ast.pack out/declaration/go.pack verbose

Go loads one file at a time without a library or dependency resolution. The Go
EmitResolver records scalar answers, late alias spans, literal values and
synthetic keyword type kinds. It also records inference fallback locations,
visibility results and inaccessible-this events. Blood binds the original file and replays
them, checking every operation and source span in sequence, then compares
declaration text and the source map byte for byte. Diagnostics are compared in
order by code, span, arguments and nested related information. A file needing
a complex checker-built type or other unsupported answer is counted by reason. This
tests the transformer independently of checker correctness. Times exclude
loading and binding. The Go timer includes checker queries and recording, the
Blood timer includes replay.

For isolated declarations, run the Go command with ISOLATED=1 and append
`isolated` after `verbose` in the Blood command. This excludes JavaScript.
Use the same mode on both sides. The Go command replaces its previous pack.

## With the checker

The replay leaves out every file whose types the checker has to build. With
CHECKER=1 nothing is recorded: each file is a program of its own with
lib.es2022.d.ts, and both sides ask their own checker, which has checked
nothing before. Text, source map and diagnostics must be equal. Only
declaration files, JSON files and the bundled libraries are left out.

    CHECKER=1 PACK=checked.pack bash tools/declarationbench/go.sh
    out/declaration/blood-declaration out/ast.pack out/declaration/checked.pack checker

A share such as `1/4` after `checker` takes every fourth file, a file name
takes that file and prints both texts. A trap ends the run; the last line then
names its file. DIR moves the files of go.sh out of out/declaration.

To count the instructions of the emit alone, REPEAT=N (Go) and `checker 0/1 N`
(Blood) emit each file N times with the same checker; subtract a run with 0.
