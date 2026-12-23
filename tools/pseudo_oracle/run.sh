#!/bin/sh
# What Go's pseudochecker gives on every file of out/ast.pack: out/pseudo_compare/go.txt.
# With an argument (part of a file name), only files whose path contains it.
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
mkdir -p out/pseudo_compare
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd .ref/typescript/tsc
cat > "$tmp/overlay.json" <<EOF
{"Replace": {
  "$PWD/cmd/pseudo_oracle/main.go": "$root/tools/pseudo_oracle/main.go",
  "$PWD/internal/pseudochecker/zz_dump.go": "$root/tools/pseudo_oracle/zz_dump.go"
}}
EOF
go build -overlay "$tmp/overlay.json" -o "$tmp/oracle" ./cmd/pseudo_oracle
cd "$root"
"$tmp/oracle" out/ast.pack out/pseudo_compare/go.txt "$@"
