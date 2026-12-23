#!/bin/sh
# run.sh OUT PROGRAM ARGS...: runs PROGRAM and writes the samples to OUT.
here=$(cd "$(dirname "$0")" && pwd)
lib="${TMPDIR:-/tmp}/threadprof-$(id -u).dylib"
[ "$lib" -nt "$here/sampler.c" ] || clang -O2 -dynamiclib -o "$lib" "$here/sampler.c" || exit 1
out=$1; shift
THREADPROF_OUT=$out DYLD_INSERT_LIBRARIES=$lib exec "$@"
