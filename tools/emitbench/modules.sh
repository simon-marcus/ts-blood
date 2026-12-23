#!/usr/bin/env bash
# Run after EMITBENCH_DIR=transform-a tools/emitbench/build.sh.
# Chain suffixes are core.ScriptTarget and core.ModuleKind numeric values.
set -uo pipefail
cd "$(dirname "$0")/../.."
dir=out/${EMITBENCH_DIR:-transform-a}
targets=(1 2 3 4 5 6 7 8 9 10 11 12 13 99)
kinds=(1 2 3 4 5 6 7 99 100 101 102 199 200)
if [[ ${1:-} == --matrix ]]; then
    set --
    for t in "${targets[@]}"; do
        for k in "${kinds[@]}"; do set -- "$@" "chain-$t-$k"; done
    done
elif (( $# == 0 )); then
    set -- es2015 esnext node preserve rewrite commonjs runtime runtime-node runtime-preserve \
        legacy legacy-2015 metadata metadata-2015 elision inline values \
        chain-99-1-helpers chain-99-99-helpers chain-2-199-helpers chain-2-200-helpers
    for i in "${!targets[@]}"; do
        set -- "$@" "chain-${targets[i]}-${kinds[i % ${#kinds[@]}]}"
    done
fi
status=0
for v in "$@"; do
    "$dir/go-emit" print out/ast.pack "modules-$v" "$dir/go-modules-$v.pack" || exit 2
    "$dir/blood-emit" "modules-$v" out/ast.pack "$dir/go-modules-$v.pack" >"$dir/$v.txt" || status=1
    grep '^Go panics:' "$dir/$v.txt" || true
    tail -1 "$dir/$v.txt"
done
exit "$status"
