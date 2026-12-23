#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
src=$PWD/tools/oracle
mkdir -p .ref/bin
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd .ref/typescript/tsc
python3 "$src/overlay.py" "$tmp"
go build -overlay "$tmp/overlay.json" -o ../../bin/oracle ./cmd/oracle
