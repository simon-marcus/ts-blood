"""Runs `deep` over cases of TypeScript, each in a process of its own: how many have the same types as in Go, and in which
todo the others stop. Called by `compare.sh corpus COUNT [SEED]`, with the two programs built.
Only cases of one file; lib.es5.d.ts comes after the case, so that todos of the library don't matter. The numbers in
the names of private names and unique symbols are ids of symbols, which differ, and are left out."""
import collections, concurrent.futures, os, random, re, subprocess, sys

go, blood, count, seed = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4]) if len(sys.argv) > 4 else 1
tsc = os.path.realpath('.ref/typescript/tsc')
lib = tsc + '/internal/bundled/libs/lib.es5.d.ts'
files = []
for d, _, names in os.walk(tsc + '/testdata/tests/cases'):
    for name in names:
        if not name.endswith('.ts') or name.endswith('.d.ts'):
            continue
        text = open(f'{d}/{name}', encoding='utf8', errors='replace').read()
        if '@filename' not in text.lower() and len(text) < 30000 and re.search(r'\b(type|interface|class)\b', text):
            files.append(f'{d}/{name}')
files.sort()
random.Random(seed).shuffle(files)
files = files[:count]


def lines(x):
    out = re.sub(rb'\xfe#\d+@', b'\xfe@', x.stdout)
    out = re.sub(rb'(\xfe@[^@\s]*)@\d+', rb'\1', out)
    return [l for l in out.split(b'\n') if l.startswith(b'0 ')]


def run(file):
    try:
        g = subprocess.run([go, 'deep', file, lib], capture_output=True, timeout=120)
        if g.returncode:
            return file, 'left out: Go stops at a syntax error', 0
        b = subprocess.run([blood, 'deep', file, lib], capture_output=True, timeout=120)
    except subprocess.TimeoutExpired:
        return file, 'TIMEOUT', 0
    want, have = lines(g), lines(b)
    for w, h in zip(want, have):
        if w != h:
            return file, 'DIFFERENT', 0
    if len(have) == len(want):
        return file, 'same', len(have)
    error = b.stderr.decode(errors='replace')
    return file, error.split('\n')[0].removeprefix('base/base.blood:11: ')[:150] or 'stopped', len(have)


kinds, examples, nodes = collections.Counter(), {}, 0
with concurrent.futures.ThreadPoolExecutor(6) as pool:
    for file, kind, equal in pool.map(run, files):
        kinds[kind] += 1
        nodes += equal
        examples.setdefault(kind, []).append(os.path.basename(file))
print(f'{len(files)} cases, {nodes} type nodes the same')
for kind, n in kinds.most_common():
    print(n, kind, ' '.join(examples[kind][:4]))
sys.exit(1 if kinds['DIFFERENT'] else 0)
