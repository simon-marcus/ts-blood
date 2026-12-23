#!/bin/sh
# Differential proof for module specifier generation against the pinned Go implementation.
# Usage: tools/specifiers_oracle/run_compare.sh [random_pairs] [seed]
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
pairs=${1:-60000}
seed=${2:-20261223}
mkdir -p out/specifiers
tools/specifiers_oracle/build.sh >/dev/null
export PATH="$HOME/.blood/bin:$PATH"
blood build tools/specifiers_oracle --release -o out/specifiers/specifiers_oracle_blood >/dev/null
python3 tools/specifiers_oracle/gen.py "$pairs" out/specifiers/random.jsonl --seed "$seed" >/dev/null
out/specifiers/specifiers_oracle run out/specifiers/random.jsonl > out/specifiers/go_random.txt
out/specifiers/specifiers_oracle_blood out/specifiers/random.jsonl out/specifiers/blood_random.txt
python3 tools/specifiers_oracle/compare.py out/specifiers/random.jsonl out/specifiers/go_random.txt out/specifiers/blood_random.txt random
[ -f out/cases.pack ] || { echo "out/cases.pack missing" >&2; exit 1; }
out/specifiers/specifiers_oracle genpack out/cases.pack out/specifiers/pack.jsonl 2>/dev/null
out/specifiers/specifiers_oracle run out/specifiers/pack.jsonl > out/specifiers/go_pack.txt
out/specifiers/specifiers_oracle_blood out/specifiers/pack.jsonl out/specifiers/blood_pack.txt
python3 tools/specifiers_oracle/compare.py out/specifiers/pack.jsonl out/specifiers/go_pack.txt out/specifiers/blood_pack.txt pack
