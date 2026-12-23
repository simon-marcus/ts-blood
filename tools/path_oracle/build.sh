#!/bin/sh
# Build the Go path oracle against the pinned TypeScript reference source.
set -eu
cd "$(dirname "$0")/../.."
[ -d .ref/typescript/tsc ] || { echo "run tools/setup.sh first" >&2; exit 1; }
mkdir -p .ref/typescript/tsc/pathoracletmp .ref/bin
cp tools/path_oracle/main.go .ref/typescript/tsc/pathoracletmp/main.go
(cd .ref/typescript/tsc && go build -o ../../../.ref/bin/path_oracle ./pathoracletmp)
echo "built .ref/bin/path_oracle"
