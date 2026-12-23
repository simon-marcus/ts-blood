#!/usr/bin/env bash
# Builds Go's side as an overlay, nothing is written into .ref. OUT is where the programs go, for more than one worktree.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$PWD/${OUT:-out/${EMITBENCH_DIR:-printer}}
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
files=
for f in main stress modules answers transformers; do files+="\"$tsc/zz_emitbench/$f.go\":\"$PWD/tools/emitbench/$f.go\","; done
files+="\"$tsc/internal/transformers/estransforms/zz_emitbench_exports.go\":\"$PWD/tools/emitbench/es_exports.go\""
printf '{"Replace":{%s}}' "$files" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-emit" ./zz_emitbench)
blood build emitbench.main -o "$dir/blood-emit"
