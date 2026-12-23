#!/bin/sh
# Fetch the pinned TypeScript source and build the reference compiler, into .ref/ (not in git).
set -eu
cd "$(dirname "$0")/.."
TAG=v7.1.2
COMMIT=715a8bf8d11b6ffac48be74167ea8caefa09e7a7
mkdir -p .ref/bin
[ -d .ref/typescript ] || git clone -q --depth 1 --branch "$TAG" https://github.com/microsoft/TypeScript .ref/typescript
have=$(git -C .ref/typescript rev-parse HEAD)
[ "$have" = "$COMMIT" ] || { echo "expected TypeScript $COMMIT, found $have" >&2; exit 1; }
(cd .ref/typescript/tsc && go build -o ../../bin/tsc-go ./cmd/tsc)
.ref/bin/tsc-go --version
