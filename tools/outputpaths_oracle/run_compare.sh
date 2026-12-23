#!/bin/sh
# Differential check of emit.sourcemap output paths against Go's internal/outputpaths. Usage:
#   tools/outputpaths_oracle/run_compare.sh [count] [seed]
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
count=${1:-2000}
seed=${2:-1}
ref=$root/.ref
ws=$ref/outputpaths_oracle_ws
mkdir -p "$ws"
rm -rf "$ws/base" "$ws/diag" "$ws/ast" "$ws/syntax" "$ws/emit" "$ws/oracle_outputpaths"
cp -R "$root/base" "$ws/base"
cp -R "$root/diag" "$ws/diag"
cp -R "$root/ast" "$ws/ast"
cp -R "$root/syntax" "$ws/syntax"
cp -R "$root/emit" "$ws/emit"
mkdir -p "$ws/oracle_outputpaths"
cp "$root/tools/outputpaths_oracle/blood_main.blood" "$ws/oracle_outputpaths/main.blood"
cat > "$ws/workspace.blood" <<'WS'
Workspace { members: ["base", "diag", "ast", "syntax", "emit", "oracle_outputpaths"] }
WS
cat > "$ws/oracle_outputpaths/package.blood" <<'PKG'
Package {
    name: "oracle_outputpaths"
    entry: "oracle_outputpaths.main"
    deps: [
        Dep { name: "base", source: .Path { path: "../base" } },
        Dep { name: "emit", source: .Path { path: "../emit" } }
    ]
}
PKG
"$root/tools/outputpaths_oracle/build.sh" >/dev/null
export PATH="$HOME/.blood/bin:$PATH"
(cd "$ws/oracle_outputpaths" && blood build -o "$ref/bin/outputpaths_oracle_blood" >/dev/null)
"$ref/bin/outputpaths_oracle" gen paths "$count" "$seed" > "$ref/outputpaths_cases.tsv"
"$ref/bin/outputpaths_oracle" run paths < "$ref/outputpaths_cases.tsv" > "$ref/outputpaths_go.tsv"
"$ref/bin/outputpaths_oracle_blood" paths "$ref/outputpaths_cases.tsv" "$ref/outputpaths_blood.tsv"
if cmp -s "$ref/outputpaths_go.tsv" "$ref/outputpaths_blood.tsv"; then
  echo "MATCH paths ($count cases)"
else
  echo "DIFF paths"
  diff -u "$ref/outputpaths_go.tsv" "$ref/outputpaths_blood.tsv" | head -60
  exit 1
fi
