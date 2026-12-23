#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$PWD/out/bind
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
printf '{"Replace":{"%s/zz_bindbench/main.go":"%s/tools/bindbench/main.go"}}' "$tsc" "$PWD" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-bind" ./zz_bindbench)
blood build harness.main -o "$dir/harness"
for ((i=0; i<${1:-5}; i++)); do
    printf 'Go    '
    "$dir/go-bind" out/bind.pack
    printf 'Blood '
    BLOOD_THREADS=1 "$dir/harness" bind-bench out/bind.pack
done
