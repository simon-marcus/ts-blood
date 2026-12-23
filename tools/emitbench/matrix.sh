#!/usr/bin/env bash
# The transformers that lower syntax and JSX over all files: each step alone, then all of the emitter for each target, module kind and jsx
# mode, and with the options of JSX and of the chain. OUT as for build.sh. Prints the variants that differ and the totals of each group,
# exit status 1 if there are any. With arguments only these groups: steps, chain, jsx, options. A thousand variants take under an hour.
set -uo pipefail
cd "$(dirname "$0")/../.."
dir=${OUT:-out/printer}
targets=(es5 es2015 es2016 es2017 es2018 es2019 es2020 es2021 es2022 es2023 es2024 es2025 es2026 esnext)
modules=(none commonjs amd umd system es2015 es2020 es2022 esnext node16 node18 node20 nodenext preserve)
modes=(preserve react react-jsx react-jsx-dev)
steps() {
    for s in jsx@jsx={react,react-jsx,react-jsx-dev} \
        {using,for-await,async,tagged-template,object-rest-spread,optional-chain,optional-catch,logical-assignment,nullish-coalescing,exponentiation}@; do
        for t in es2015 es2017 esnext; do echo "${s/@/@$t,}"; done
    done | sed 's/,$//'
    for t in "${targets[@]}"; do echo "es@$t"; echo "es@$t,set"; echo "erase+es@$t"; done
}
chain() { for t in "${targets[@]}"; do for m in "${modules[@]}"; do for j in "${modes[@]}"; do echo "modules-chain-99-99@$t,module=$m,jsx=$j"; done; done; done; }
jsx() {
    for t in "${targets[@]}"; do for j in react react-jsx react-jsx-dev; do for m in commonjs esnext; do
        for o in jsxFactory=h jsxFactory=h.x,jsxFragmentFactory=F jsxImportSource=preact reactNamespace=Foo; do echo "modules-chain-99-99@$t,module=$m,jsx=$j,$o"; done
    done; done; done
}
options() {
    for t in "${targets[@]}"; do for m in commonjs esnext; do for o in set legacy legacy,metadata legacy,set helpers isolated verbatim; do
        echo "modules-chain-99-99@$t,module=$m,jsx=react-jsx,$o"
    done; done; done
}
status=0
for group in ${*:-steps chain jsx options}; do
    variants=0 equal=0 different=0 skipped=0
    while read -r v; do
        "$dir/go-emit" print out/ast.pack "$v" "$dir/go-matrix.pack" || exit 2
        line=$("$dir/blood-emit" "$v" out/ast.pack "$dir/go-matrix.pack" 2>&1 | tail -1)
        if [[ ! $line =~ equal\ ([0-9]+)\ different\ ([0-9]+)\ .*panics\ ([0-9]+)$ ]]; then echo "$v: no result: $line"; status=1; continue; fi
        variants=$((variants + 1)) equal=$((equal + BASH_REMATCH[1])) different=$((different + BASH_REMATCH[2])) skipped=$((skipped + BASH_REMATCH[3]))
        if ((BASH_REMATCH[2])); then echo "$line"; status=1; fi
    done < <("$group")
    echo "$group: variants $variants equal $equal different $different skipped because Go panics $skipped"
done
rm -f "$dir/go-matrix.pack"
exit $status
