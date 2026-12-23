#!/usr/bin/env bash
# Builds Go's side as an overlay, nothing is written into .ref.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$PWD/out/${EMITBENCH_DIR:-printer}
mkdir -p "$dir"
tsc=$(cd .ref/typescript/tsc && pwd -P)
printf '{"Replace":{"%s/zz_emitbench/main.go":"%s/tools/emitbench/main.go","%s/zz_emitbench/stress.go":"%s/tools/emitbench/stress.go","%s/zz_emitbench/modules.go":"%s/tools/emitbench/modules.go","%s/zz_emitbench/answers.go":"%s/tools/emitbench/answers.go","%s/internal/transformers/estransforms/zz_emitbench_exports.go":"%s/tools/emitbench/es_exports.go"}}' "$tsc" "$PWD" "$tsc" "$PWD" "$tsc" "$PWD" "$tsc" "$PWD" "$tsc" "$PWD" >"$dir/overlay.json"
(cd "$tsc" && go build -overlay "$dir/overlay.json" -o "$dir/go-emit" ./zz_emitbench)
blood build emitbench.main -o "$dir/blood-emit"
