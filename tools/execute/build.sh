#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
mkdir -p out/execute
blood build --release tsc.main -o out/execute/tsc
mkdir -p out/execute/loc
cp diag/loc/*.json.gz out/execute/loc/
blood build --release replay.main -o out/execute/replay
