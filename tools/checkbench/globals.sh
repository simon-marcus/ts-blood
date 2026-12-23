#!/usr/bin/env bash
# Stage 1. globals.sh [es5|default] [scope|declared|members]
# Member names that encode symbol identity use the symbol's allocation ordinal
# in both dumps. CHECKBENCH_RAW_SYMBOL_IDS=1 prints Go's process IDs instead.
# Or: compare.sh members /absolute/path/to/file.d.ts ... (in program order).
set -euo pipefail
cd "$(dirname "$0")/../.."
libs=$PWD/.ref/typescript/tsc/internal/bundled/libs
case ${2:-members} in scope|declared|members) ;; *) exit 2 ;; esac
case ${1:-es5} in
    es5) files=("$libs/lib.es5.d.ts") ;;
    default)
        work=$(mktemp -d)
        trap 'rm -rf "$work"' EXIT
        touch "$work/empty.ts"
        .ref/bin/tsc-go --ignoreConfig --listFilesOnly "$work/empty.ts" > "$work/list"
        files=()
        while IFS= read -r path; do
            case $path in bundled:///libs/*) files+=("$libs/${path##*/}") ;; esac
        done < "$work/list"
        test "${#files[@]}" -gt 1 ;;
    *) exit 2 ;;
esac
tools/checkbench/compare.sh "${2:-members}" "${files[@]}"
