#!/bin/sh
# Build the Go module specifier oracle inside the pinned TypeScript module via a Go overlay.
set -eu
cd "$(dirname "$0")/../.."
[ -d .ref/typescript/tsc ] || { echo "run tools/setup.sh first" >&2; exit 1; }
mkdir -p out/specifiers
root=$PWD
cat > out/specifiers/go_overlay.json <<JSON
{"Replace":{"$root/.ref/typescript/tsc/specifiersoverlay/main.go":"$root/tools/specifiers_oracle/main.go"}}
JSON
(cd .ref/typescript/tsc && go build -overlay "$root/out/specifiers/go_overlay.json" -o "$root/out/specifiers/specifiers_oracle" ./specifiersoverlay)
echo "built out/specifiers/specifiers_oracle"
