#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p out/program
dest=$(cd out/program && pwd -P)
tool=$PWD/tools/program_oracle
tmp=$(mktemp -d "$dest/overlay.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cd -P .ref/typescript/tsc
python3 "$tool/overlay.py" "$tmp"
go build -overlay="$tmp/overlay.json" -o "$dest/oracle" ./cmd/oracle
