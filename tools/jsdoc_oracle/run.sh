#!/bin/sh
# What Go gives for JSDoc on request and for reparsed clones, for all files of out/ast.pack: out/jsdoc/lazy.pack
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
mkdir -p out/jsdoc
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd .ref/typescript/tsc
cat > "$tmp/overlay.json" <<EOF
{"Replace": {
  "$PWD/cmd/jsdoc_oracle/main.go": "$root/tools/jsdoc_oracle/main.go",
  "$PWD/internal/parser/oracle_export.go": "$root/tools/jsdoc_oracle/parser_export.go"
}}
EOF
go build -overlay "$tmp/overlay.json" -o "$tmp/oracle" ./cmd/jsdoc_oracle
cd "$root"
"$tmp/oracle" out/ast.pack out/jsdoc/lazy.pack
