#!/usr/bin/env bash
# tsc started in a folder reached through a link, and with a $PWD that is wrong, against tsc-go: links.sh PATH/TO/tsc
set -euo pipefail
cd "$(dirname "$0")/../.."
go=$PWD/.ref/bin/tsc-go tsc=$(realpath "$1") work=$(mktemp -d) status=0
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/real/src"
echo 'export const a: string = 1' >"$work/real/src/a.ts"
echo '{"compilerOptions":{"outDir":"dist","rootDir":"src","listEmittedFiles":true}}' >"$work/real/tsconfig.json"
ln -s real "$work/link"
run() { (cd "$1"; [ "$2" = keep ] || export PWD="$2"; shift 2; "$@" 2>&1; echo "exit $?") || true; }
for args in "" "--rootDir src" "--listFiles" "--outDir ../o" "--explainFiles --noEmit" "--rootDir $work/link/src" "-p $work/real" "-p $work/link"; do
    for dir in link real link/src; do
        for pwd in keep /tmp; do
            if ! diff <(run "$work/$dir" $pwd "$go" $args) <(run "$work/$dir" $pwd "$tsc" $args); then echo "different: tsc $args in $dir, PWD $pwd"; status=1; fi
        done
    done
done
[ $status = 0 ] && echo "48 runs, all the same"
exit $status
