#!/bin/sh
# Differential verification of package `base` against Go's internal/{jsnum,stringutil,core,semver,json}.
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
src=$root/tools/base_oracle
mkdir -p "$root/out/base_oracle_ws"

# 1. Build Blood oracle binary against local `base` without touching workspace.blood.
rm -rf "$root/out/base_oracle_ws/base" "$root/out/base_oracle_ws/oracle"
cp -R "$root/base" "$root/out/base_oracle_ws/base"
mkdir -p "$root/out/base_oracle_ws/oracle"
cp "$src/blood_oracle.blood" "$root/out/base_oracle_ws/oracle/main.blood"
cat > "$root/out/base_oracle_ws/oracle/package.blood" << 'EOF'
Package {
    name: "base_oracle"
    entry: "base_oracle.main"
    deps: [
        Dep { name: "base" }
    ]
}
EOF
cat > "$root/out/base_oracle_ws/workspace.blood" << 'EOF'
Workspace {
    members: ["base", "oracle"]
    toolchain: "0.0.19"
}
EOF
(cd "$root/out/base_oracle_ws" && blood build base_oracle.main -o "$root/out/blood-base-oracle")

# 2. Build Go oracle using a read-only -overlay inside .ref/typescript/tsc.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(
    cd -P "$root/.ref/typescript/tsc"
    python3 - "$src/go_oracle.go" "$tmp/overlay.json" << 'PY'
import json, sys
from pathlib import Path
src = Path(sys.argv[1]).resolve()
out = Path(sys.argv[2])
overlay = {str(Path("cmd/base_oracle/main.go").absolute()): str(src)}
out.write_text(json.dumps({"Replace": overlay}))
PY
    go build -overlay "$tmp/overlay.json" -o "$root/out/go-base-oracle" ./cmd/base_oracle
)

# 3. Collect real TypeScript and JSON files from .ref/typescript.
find -L "$root/.ref/typescript/tsc/testdata" -name '*.ts' | sort > "$tmp/ts_files.txt"
find -L "$root/.ref/typescript" -maxdepth 4 -name '*.json' -not -path '*/node_modules/*' | sort > "$tmp/json_files.txt"
find -L "$root/.ref/typescript/tsc/testdata" -name '*.json' | sort >> "$tmp/json_files.txt"

# 4. Run Blood oracle piped directly into Go oracle for byte-for-byte comparison.
"$root/out/blood-base-oracle" "$tmp/ts_files.txt" "$tmp/json_files.txt" \
    | "$root/out/go-base-oracle" "$tmp/ts_files.txt" "$tmp/json_files.txt"
