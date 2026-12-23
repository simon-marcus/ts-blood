#!/bin/sh
# Build the Go path oracle against the pinned TypeScript reference source.
set -eu
cd "$(dirname "$0")/../.."
[ -d .ref/typescript/tsc ] || { echo "run tools/setup.sh first" >&2; exit 1; }
mkdir -p .ref/typescript/tsc/outputpathsoracletmp .ref/bin
cp tools/outputpaths_oracle/main.go .ref/typescript/tsc/outputpathsoracletmp/main.go
(cd .ref/typescript/tsc && go build -o ../../../.ref/bin/outputpaths_oracle ./outputpathsoracletmp)
echo "built .ref/bin/outputpaths_oracle"
