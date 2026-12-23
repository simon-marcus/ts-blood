#!/bin/sh
# Differential verification of package `base` against Go's internal/{jsnum,stringutil,core,semver,json}.
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
src=$root/tools/base_oracle
arch=${GOARCH:-$(go env GOARCH)}
case "$arch" in
    arm64|amd64) ;;
    *) echo "unsupported architecture: $arch" >&2; exit 1 ;;
esac
set --
if [ "$arch" = amd64 ] && [ "$(uname -sm)" = "Darwin arm64" ]; then
    set -- --target x86_64-apple-darwin --lto full
fi
ws=$root/out/base_oracle_ws_$arch
mkdir -p "$ws"

# 1. Build Blood oracle binary against local `base` without touching workspace.blood.
rm -rf "$ws/base" "$ws/oracle"
cp -R "$root/base" "$ws/base"
cp "$src/math_access.blood" "$ws/base/jsnum/"
mkdir -p "$ws/oracle"
cp "$src/blood_oracle.blood" "$ws/oracle/main.blood"
cat > "$ws/oracle/package.blood" << 'EOF'
Package {
    name: "base_oracle"
    entry: "base_oracle.main"
    deps: [
        Dep { name: "base" }
    ]
}
EOF
cat > "$ws/workspace.blood" << 'EOF'
Workspace {
    members: ["base", "oracle"]
    toolchain: "0.0.19"
}
EOF
(cd "$ws" && blood build base_oracle.main "$@" -o "$root/out/blood-base-oracle-$arch")

# 2. Build Go oracle using a read-only -overlay inside .ref/typescript/tsc.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(
    cd -P "$root/.ref/typescript/tsc"
    python3 - "$src" "$tmp/overlay.json" << 'PY'
import json, sys
from pathlib import Path
src = Path(sys.argv[1]).resolve()
out = Path(sys.argv[2])
overlay = {str(Path("cmd/base_oracle", f.name).absolute()): str(f) for f in src.glob("*.go")}
out.write_text(json.dumps({"Replace": overlay}))
PY
    go build -overlay "$tmp/overlay.json" -o "$root/out/go-base-oracle-$arch" ./cmd/base_oracle
)

"$root/out/go-base-oracle-$arch" "$root/out/blood-base-oracle-$arch" "$tmp"
