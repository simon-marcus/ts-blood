#!/usr/bin/env bash
# Stage 2. Preorder, including heritage references. Each line starts with file index,
# start, end and kind, followed by the stage 1 type and ordered members.
# Pass absolute paths for a smaller program, or none for every bundled library.
set -euo pipefail
cd "$(dirname "$0")/../.."
export LC_ALL=C
if [ "$#" -eq 0 ]; then set -- "$PWD"/.ref/typescript/tsc/internal/bundled/libs/lib.*.d.ts; fi
exec tools/checkbench/compare.sh nodes "$@"
