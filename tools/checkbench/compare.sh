#!/usr/bin/env bash
# Compares the types that every checker has, in three sets of options, with Go's: id, flags, object flags, contents.
# Left out: the types that initializeChecker finds in the global scope (global*, *ArrayType), see globals.sh.
# `compare.sh deep /absolute/file.d.ts ...` compares members, signatures and constraints of the type of every type node.
# `compare.sh corpus COUNT [SEED]` does that for so many cases of TypeScript and tells in which todos they stop.
# `compare.sh bench` prints what the most frequent reads take in both, in ns, in order and scattered.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
here=$PWD/tools/checkbench
go=$(cd .ref/typescript/tsc && pwd -P)
# An overlay: nothing is written into .ref, which others use at the same time.
python3 "$here/overlay.py" "$go" "$work"
(cd "$go" && go build -overlay "$work/overlay.json" -o "$work/go_types" ./zz_checkbench)
if [ "${1:-}" = bench ]; then
    blood build checkbench.main -o "$work/blood_types" > /dev/null
    paste -d '\n' <("$work/go_types" bench | sed 's/^/Go    /') <("$work/blood_types" bench | sed 's/^/Blood /')
    exit
fi
blood build checkbench.main -o "$work/blood_types" --dev > /dev/null
if [ "${1:-}" = corpus ]; then python3 tools/checkbench/corpus.py "$work/go_types" "$work/blood_types" "${@:2}"; exit; fi
if [ "$#" -gt 1 ]; then
    unit=globals
    if [ "$1" = nodes ] || [ "$1" = deep ]; then unit="type nodes"; fi
    "$work/go_types" "$@" > "$work/go.txt"
    if ! "$work/blood_types" "$@" > "$work/blood.txt"; then
        count=$(wc -l < "$work/blood.txt")
        echo "Blood stopped after $count of $(wc -l < "$work/go.txt") $unit" >&2
        # BSD head rejects -n 0 when initialization traps before the first record.
        if ((count > 0)); then
            head -n "$((count))" "$work/go.txt" > "$work/prefix.txt"
        else
            : > "$work/prefix.txt"
        fi
        diff -u "$work/prefix.txt" "$work/blood.txt"
        exit 1
    fi
    diff -u "$work/go.txt" "$work/blood.txt"
    echo "$1: $(wc -l < "$work/go.txt") $unit in $(($# - 1)) files, all the same"
    exit
fi
status=0
for mode in strict loose exact; do
    "$work/go_types" $mode | grep -v '^global\|^[A-Za-z]*ArrayType ' > "$work/go.txt"
    "$work/blood_types" $mode > "$work/blood.txt"
    if diff "$work/go.txt" "$work/blood.txt"; then echo "$mode: $(wc -l < "$work/go.txt") types, all the same"; else status=1; fi
done
exit $status
