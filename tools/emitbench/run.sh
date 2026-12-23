#!/usr/bin/env bash
# Compares all variants, or those of the command line. Exit status 1 if anything differs. OUT as for build.sh.
set -uo pipefail
cd "$(dirname "$0")/../.."
dir=${OUT:-out/${EMITBENCH_DIR:-printer}}
status=0
for v in ${*:-plain no-comments newlines jsdoc-style synthetic single-line cloned erased stress}; do
    $dir/go-emit print out/ast.pack $v $dir/go-$v.pack || exit 2
    $dir/blood-emit $v out/ast.pack $dir/go-$v.pack >$dir/$v.txt || status=1
    tail -1 $dir/$v.txt
done
exit $status
