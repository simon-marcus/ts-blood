#!/bin/sh
# What Go's grammar functions report on every file of out/ast.pack: out/grammar_compare/go.txt.
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
mkdir -p out/grammar_compare
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd .ref/typescript/tsc
cat > "$tmp/overlay.json" <<EOF
{"Replace": {
  "$PWD/cmd/grammar_oracle/main.go": "$root/tools/grammar_oracle/main.go",
  "$PWD/internal/checker/zz_grammar.go": "$root/tools/grammar_oracle/zz_grammar.go"
}}
EOF
go build -overlay "$tmp/overlay.json" -o "$tmp/oracle" ./cmd/grammar_oracle
cd "$root"
"$tmp/oracle" out/ast.pack out/grammar_compare/go.txt
