#!/bin/sh
# Compares every token of the 16,700 distinct test files with Go's scanner, then the speed.
# Needs tools/setup.sh and out/ast.pack (tools/oracle/README.md).
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
export PATH="$HOME/.blood/bin:$PATH"
go_src=.ref/typescript/tsc/scanoracletmp
mkdir -p "$go_src" .ref/bin
cp syntax/tools/scan_oracle.go "$go_src/main.go"
(cd .ref/typescript/tsc && go build -o ../../bin/scan_oracle ./scanoracletmp)
(cd syntax/tools/scan_compare && blood build --release -o "$root/.ref/bin/scan_compare" >/dev/null)
.ref/bin/scan_oracle pack out/ast.pack > .ref/tokens.txt
.ref/bin/scan_compare .ref/tokens.txt
files=".ref/typescript/tsc/testdata/fixtures/compiler/checker.ts .ref/typescript/tsc/internal/bundled/libs/lib.dom.d.ts"
# shellcheck disable=SC2086
.ref/bin/scan_oracle bench --iters 40 $files
# shellcheck disable=SC2086
.ref/bin/scan_compare --bench --iters 40 $files
