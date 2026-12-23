#!/usr/bin/env bash
# Compares all variants. Exit status 1 if anything differs.
set -uo pipefail
cd "$(dirname "$0")/../.."
status=0
for v in ${*:-plain no-comments newlines jsdoc-style synthetic single-line cloned erased stress}; do
    out/printer/go-emit print out/ast.pack $v out/printer/go-$v.pack || exit 2
    out/printer/blood-emit $v out/ast.pack out/printer/go-$v.pack >out/printer/$v.txt || status=1
    tail -1 out/printer/$v.txt
done
exit $status
