#!/usr/bin/env bash
# Build and run a small Go oracle program inside the reference module so it can
# import internal packages.  Usage: tools/oracle/build.sh NAME [ARGS...]
set -euo pipefail
cd "$(dirname "$0")/../.."
name="${1:?usage: tools/oracle/build.sh NAME [ARGS...]}"
shift
mkdir -p .ref/typescript/tsc/oracle
cp "tools/oracle/$name.go" .ref/typescript/tsc/oracle/main.go
(cd .ref/typescript/tsc && go run ./oracle "$@")
