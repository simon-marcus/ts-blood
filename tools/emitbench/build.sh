#!/usr/bin/env bash
# Builds Go's side as an overlay, nothing is written into .ref.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$PWD/out/printer
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
printf '{"Replace":{"%s/zz_emitbench/main.go":"%s/tools/emitbench/main.go","%s/zz_emitbench/stress.go":"%s/tools/emitbench/stress.go"}}' "$tsc" "$PWD" "$tsc" "$PWD" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-emit" ./zz_emitbench)
blood build emitbench.main -o "$dir/blood-emit"
