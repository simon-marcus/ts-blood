#!/usr/bin/env bash
# usage: run.sh [RUNS] [PACK [FILTER]]; THREADS=1 unless set
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$PWD/out/bindbench
threads=${THREADS:-1}
runs=${1:-5}
shift || true
[ $# -gt 0 ] || set -- out/bind.pack
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
printf '{"Replace":{"%s/zz_bindbench/main.go":"%s/tools/bindbench/main.go"}}' "$tsc" "$PWD" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-bind" ./zz_bindbench)
blood build harness.main -o "$dir/harness"
for ((i=0; i<runs; i++)); do
    printf 'Go    '
    GOMAXPROCS=$threads "$dir/go-bind" "$@"
    printf 'Blood '
    BLOOD_THREADS=$threads "$dir/harness" bind-bench "$@"
done
