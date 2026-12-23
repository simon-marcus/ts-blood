#!/bin/sh
# Build and run the source map proof against out/cases.pack.
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
ref=$root/.ref
ws=$ref/sourcemap_proof_ws
mkdir -p "$ws"
rm -rf "$ws/base" "$ws/diag" "$ws/ast" "$ws/syntax" "$ws/emit" "$ws/harness" "$ws/sourcemap_proof"
cp -R "$root/base" "$ws/base"
cp -R "$root/diag" "$ws/diag"
cp -R "$root/ast" "$ws/ast"
cp -R "$root/syntax" "$ws/syntax"
cp -R "$root/emit" "$ws/emit"
cp -R "$root/harness" "$ws/harness"
mkdir -p "$ws/sourcemap_proof"
cp "$root/tools/sourcemap_proof/main.blood" "$ws/sourcemap_proof/main.blood"
cat > "$ws/workspace.blood" <<'WS'
Workspace { members: ["base", "diag", "ast", "syntax", "emit", "harness", "sourcemap_proof"] }
WS
cp "$root/tools/sourcemap_proof/package.blood" "$ws/sourcemap_proof/package.blood"
export PATH="$HOME/.blood/bin:$PATH"
(cd "$ws/sourcemap_proof" && blood build -o "$ref/bin/sourcemap_proof" >/dev/null)
"$ref/bin/sourcemap_proof" "$root/out/cases.pack"
