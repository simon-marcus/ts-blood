#!/usr/bin/env bash
# Compares the types that every checker has, in three sets of options, with Go's: id, flags, object flags, contents.
# Left out: the types that initializeChecker finds in the global scope (global*, *ArrayType), as that isn't ported.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
here=$PWD/tools/checkbench
go=$(cd .ref/typescript/tsc && pwd -P)
# An overlay: nothing is written into .ref, which others use at the same time.
printf '{"Replace":{"%s/internal/checker/zz_dump.go":"%s/go_types.go","%s/zz_checkbench/main.go":"%s/go_main.go"}}' \
    "$go" "$here" "$go" "$here" > "$work/overlay.json"
(cd "$go" && go build -overlay "$work/overlay.json" -o "$work/go_types" ./zz_checkbench)
blood build checkbench.main -o "$work/blood_types" --dev > /dev/null
status=0
for mode in strict loose exact; do
    "$work/go_types" $mode | grep -v '^global\|^[A-Za-z]*ArrayType ' > "$work/go.txt"
    "$work/blood_types" $mode > "$work/blood.txt"
    if diff "$work/go.txt" "$work/blood.txt"; then echo "$mode: $(wc -l < "$work/go.txt") types, all the same"; else status=1; fi
done
exit $status
