#!/bin/sh
# Differential check of base.path against Go's internal/tspath. Usage:
#   tools/path_oracle/run_compare.sh [suite] [count] [seed]
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
suite=${1:-basic}
count=${2:-2000}
seed=${3:-1}
ref=$root/.ref
ws=$ref/path_oracle_ws
mkdir -p "$ws"
rm -rf "$ws/base" "$ws/oracle_path"
cp -R "$root/base" "$ws/base"
mkdir -p "$ws/oracle_path"
cp "$root/tools/path_oracle/blood_main.blood" "$ws/oracle_path/main.blood"
cat > "$ws/workspace.blood" <<'WS'
Workspace { members: ["base", "oracle_path"] }
WS
cat > "$ws/oracle_path/package.blood" <<'PKG'
Package {
    name: "oracle_path"
    entry: "oracle_path.main"
    deps: [Dep { name: "base", source: .Path { path: "../base" } }]
}
PKG
"$root/tools/path_oracle/build.sh" >/dev/null
export PATH="$HOME/.blood/bin:$PATH"
(cd "$ws/oracle_path" && blood build -o "$ref/bin/path_oracle_blood" >/dev/null)
"$ref/bin/path_oracle" gen "$suite" "$count" "$seed" > "$ref/cases_$suite.tsv"
"$ref/bin/path_oracle" run "$suite" < "$ref/cases_$suite.tsv" > "$ref/go_$suite.tsv"
"$ref/bin/path_oracle_blood" "$suite" "$ref/cases_$suite.tsv" "$ref/blood_$suite.tsv"
if cmp -s "$ref/go_$suite.tsv" "$ref/blood_$suite.tsv"; then
  echo "MATCH $suite ($count cases)"
else
  echo "DIFF $suite"
  diff -u "$ref/go_$suite.tsv" "$ref/blood_$suite.tsv" | head -40
  exit 1
fi
