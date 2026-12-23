#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=${DIR:-$PWD/out/declaration}
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
printf '{"Replace":{"%s/zz_declarationbench/main.go":"%s/tools/declarationbench/main.go"}}' "$tsc" "$PWD" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-declaration" ./zz_declarationbench)
GOMAXPROCS=4 "$dir/go-declaration" out/ast.pack "$dir/${PACK:-go.pack}"
