#!/usr/bin/env bash
# Compares the types that every checker has, in three sets of options, with Go's: id, flags, object flags, contents.
# Left out: the types that initializeChecker finds in the global scope (global*, *ArrayType), see globals.sh.
# `compare.sh bench` prints what the most frequent reads take in both, in ns, in order and scattered.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
here=$PWD/tools/checkbench
go=$(cd .ref/typescript/tsc && pwd -P)
# An overlay: nothing is written into .ref, which others use at the same time.
printf '{"Replace":{"%s/internal/checker/zz_dump.go":"%s/go_types.go","%s/internal/checker/zz_globals.go":"%s/go_globals.go","%s/internal/checker/zz_reads.go":"%s/reads.go","%s/zz_checkbench/main.go":"%s/go_main.go"}}' \
    "$go" "$here" "$go" "$here" "$go" "$here" "$go" "$here" > "$work/overlay.json"
(cd "$go" && go build -overlay "$work/overlay.json" -o "$work/go_types" ./zz_checkbench)
if [ "${1:-}" = bench ]; then
    blood build checkbench.main -o "$work/blood_types" > /dev/null
    paste -d '\n' <("$work/go_types" bench | sed 's/^/Go    /') <("$work/blood_types" bench | sed 's/^/Blood /')
    exit
fi
blood build checkbench.main -o "$work/blood_types" --dev > /dev/null
if [ "$#" -gt 1 ]; then
    "$work/go_types" "$@" > "$work/go.txt"
    "$work/blood_types" "$@" > "$work/blood.txt" || { echo "Blood stopped after $(wc -l < "$work/blood.txt") of $(wc -l < "$work/go.txt") globals" >&2; exit 1; }
    diff -u "$work/go.txt" "$work/blood.txt"
    echo "$1: $(wc -l < "$work/go.txt") globals in $(($# - 1)) files, all the same"
    exit
fi
status=0
for mode in strict loose exact; do
    "$work/go_types" $mode | grep -v '^global\|^[A-Za-z]*ArrayType ' > "$work/go.txt"
    "$work/blood_types" $mode > "$work/blood.txt"
    if diff "$work/go.txt" "$work/blood.txt"; then echo "$mode: $(wc -l < "$work/go.txt") types, all the same"; else status=1; fi
done
exit $status
