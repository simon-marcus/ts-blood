#!/usr/bin/env bash
# Build and run a small Go oracle program inside the reference module so it can
# import internal packages.  Usage: tools/oracle/build.sh NAME [ARGS...]
set -euo pipefail
cd "$(dirname "$0")/../.."
# With no arguments build the baseline exporter, without modifying the Go tree.
if (( $# == 0 )); then
    src=$PWD/tools/oracle
    mkdir -p .ref/bin
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    cd -P .ref/typescript/tsc
    python3 "$src/overlay.py" "$tmp"
    go build -overlay "$tmp/overlay.json" -o ../../bin/oracle ./cmd/oracle
    exit
fi
name=$1
shift
mkdir -p .ref/typescript/tsc/oracle
cp "tools/oracle/$name.go" .ref/typescript/tsc/oracle/main.go
(cd .ref/typescript/tsc && go run ./oracle "$@")
