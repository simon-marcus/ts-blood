#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
mkdir -p out/execute
case "${1:---release}" in
    --release) blood build --release --lto thin tsc.main -o out/execute/tsc ;;
    --dev) blood build --dev tsc.main -o out/execute/tsc ;;
    *) echo "usage: $0 [--dev|--release]" >&2; exit 2 ;;
esac
mkdir -p out/execute/loc
cp diag/loc/*.json.gz out/execute/loc/
blood build --dev replay.main -o out/execute/replay
