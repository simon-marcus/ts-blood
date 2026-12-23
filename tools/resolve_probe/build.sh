#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p "${1:-out/resolve_probe}"
dest=$(cd "${1:-out/resolve_probe}" && pwd -P)
tsc=$(cd .ref/typescript/tsc && pwd -P)
python3 - "$tsc" "$PWD" >"$dest/overlay.json" <<'PY'
import json, sys
_, tsc, root = sys.argv
print(json.dumps({"Replace": {tsc + "/zz_resolve_probe/main.go": root + "/tools/resolve_probe/main.go"}}))
PY
(cd "$tsc" && go build -overlay "$dest/overlay.json" -o "$dest/go-resolve" ./zz_resolve_probe)
blood build resolve_probe.main -o "$dest/probe"
