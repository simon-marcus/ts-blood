#!/bin/sh
# --release and --dev build in a minute, for daily work. --pgo is the compiler to publish and measure (tools/pgo/build.py).
set -eu
cd "$(dirname "$0")/../.."
mkdir -p out/execute
replay=--dev
case "${1:---release}" in
    --release) blood build --release --lto thin tsc.main -o out/execute/tsc ;;
    --dev) blood build --dev tsc.main -o out/execute/tsc ;;
    --pgo) python3 tools/pgo/build.py; replay="--release --lto thin --pgo use=out/pgo/tsc.profdata" ;;
    *) echo "usage: $0 [--dev|--release|--pgo]" >&2; exit 2 ;;
esac
mkdir -p out/execute/loc
cp diag/loc/*.json.gz out/execute/loc/
# shellcheck disable=SC2086
blood build $replay replay.main -o out/execute/replay
