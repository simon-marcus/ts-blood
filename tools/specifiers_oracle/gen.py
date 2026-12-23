#!/usr/bin/env python3
"""Generate random trees and file pairs for the module specifier differential oracle."""
import argparse
import json
import random
import posixpath

MODULE_RES = [1, 2, 3, 99, 100, 0]
MODULE_KINDS = [0, 1, 99, 100, 101, 102, 199, 200, 7]
TARGETS = [0, 2, 9, 99, 13]
JSX = [0, 1, 2, 4, 5]

def rand_tri(r):
    return r.choice([None, True, False])

def phex(s):
    return s.encode('utf-8').hex()

def make_case(r, cid, source_counter):
    cs = r.random() < 0.8
    base = '/'
    mr = r.choice(MODULE_RES)
    # ensure every mode appears often; random uniform over wire values
    opts = {
        'module': r.choice(MODULE_KINDS),
        'module_resolution': mr,
        'target': r.choice(TARGETS),
        'jsx': r.choice(JSX),
        'allow_importing_ts_extensions': rand_tri(r),
        'rewrite_relative_import_extensions': rand_tri(r),
        'resolve_package_json_exports': rand_tri(r),
        'resolve_package_json_imports': rand_tri(r),
        'resolve_json_module': rand_tri(r),
        'no_dts_resolution': rand_tri(r),
        'strict': rand_tri(r),
        'allow_js': rand_tri(r),
        'check_js': rand_tri(r),
        'composite': rand_tri(r),
        'declaration': rand_tri(r),
        'declaration_map': rand_tri(r),
        'emit_declaration_only': rand_tri(r),
        'allow_arbitrary_extensions': rand_tri(r),
        'custom_conditions': r.sample(['custom', 'development', 'browser', 'node'], r.randrange(0, 3)),
        'module_suffixes': r.sample(['.custom', '.web'], r.randrange(0, 2)),
        'paths': None,
        'paths_base_path': '',
        'base_url': '',
        'config_file_path': '',
        'root_dirs': [],
        'out_dir': '',
        'declaration_dir': '',
    }
    files = {}  # path -> bytes/text (str)
    imports = {}  # path -> list of {text, resolved, mode}
    dirs = set(['/'])

    def add_dir(d):
        cur = ''
        for part in d.split('/'):
            if part == '':
                continue
            cur += '/' + part
            dirs.add(cur)

    def add_file(path, text='', imp=None):
        files[path] = text
        add_dir(posixpath.dirname(path))
        if imp is not None:
            imports[path] = imp

    # package directories
    pkg_root = '/node_modules/pkg'
    add_dir(pkg_root)
    pkg_files = [
        ('index.d.ts', ''),
        ('index.js', ''),
        ('index.mjs', ''),
        ('index.cjs', ''),
        ('lib/utils.d.ts', ''),
        ('lib/utils.js', ''),
        ('dist/internal/file.ts', ''),
        ('dist/internal/file.js', ''),
        ('dist/internal/index.ts', ''),
        ('src/thing.ts', ''),
        ('src/things/thing1/index.ts', ''),
        ('src/things/thing2/index.d.ts', ''),
        ('features/a.ts', ''),
        ('features/b.tsx', ''),
        ('types/index.d.ts', ''),
        ('sub/index.mts', ''),
        ('sub/index.d.mts', ''),
    ]
    for rel, text in pkg_files:
        add_file(pkg_root + '/' + rel, text)
    exports_variants = [
        None,
        './index.js',
        {'types': './types/index.d.ts', 'default': './index.js'},
        {'./lib/': {'types': './lib/', 'default': './lib/'}, './src/*': './src/*.ts'},
        {'.': {'types': './types/index.d.ts', 'import': './index.mjs', 'require': './index.cjs'},
         './lib/*': {'types': './lib/*.d.ts', 'default': './lib/*.js'},
         './dist/internal/*': './dist/internal/*.ts',
         './features/*': './features/*',
         './sub': './sub/index.mts'},
        {'.': './types/index.d.ts', './dist/*': './dist/*.js', './feature/*': './features/*.ts'},
        [{'types': './types/index.d.ts'}, './index.js'],
        None,
    ]
    pkg_imports_variants = [
        None,
        {'#internal': './src/thing.ts', '#internal/*': './features/*.ts', '#utils/': './lib/'},
        {'#internal/': {'types': './src/', 'default': './src/'}, '#internal/*': ['./sr' + 'c/*.ts', './features/*.ts']},
        {'#internal': {'types': './types/index.d.ts', 'default': './index.js'}, '#internal/*': './src/*.ts', '#/bad': './src/thing.ts'},
        {},
    ]
    type_versions_variant = r.choice([
        None,
        {'*': {'pkg/*': ['types/*'], 'pkg/thing': ['src/thing.ts']}},
        {'>=7.0.0': {'*': ['dist/internal/*']}},
    ])
    pkgjson = {'name': 'pkg'}
    if r.random() < 0.5:
        pjson_type = r.choice(['module', 'commonjs', 'invalid'])
        pkgjson['type'] = pjson_type
    main_field = r.choice(['index.js', './index.js', 'dist/internal/file.js', None])
    if main_field is not None:
        pkgjson['main'] = main_field
    types_field = r.choice(['types/index.d.ts', 'index.d.ts', './types/index.d.ts', None])
    if types_field is not None:
        pkgjson['types'] = types_field
    if r.random() < 0.2:
        pkgjson['typings'] = r.choice(['index.d.ts', 'types/index.d.ts'])
    ev = r.choice(exports_variants)
    if ev is not None:
        pkgjson['exports'] = ev
    iv = r.choice(pkg_imports_variants)
    if iv is not None:
        pkgjson['imports'] = iv
    if type_versions_variant is not None:
        pkgjson['typesVersions'] = type_versions_variant
    if r.random() < 0.06:
        pkgjson_text = '{ "name": "pkg", bad json'
    else:
        pkgjson_text = json.dumps(pkgjson)
    add_file(pkg_root + '/package.json', pkgjson_text)

    # scoped package
    scoped = '/node_modules/@scope/other'
    add_dir(scoped)
    for rel in ['index.d.ts', 'index.js', 'lib/a.ts', 'lib/a.js', 'package.json']:
        add_file(scoped + '/' + rel, '')
    scoped_json = {'name': '@scope/other', 'types': 'index.d.ts', 'main': 'index.js'}
    if r.random() < 0.5:
        scoped_json['exports'] = {'.': {'types': './index.d.ts', 'default': './index.js'}, './lib/*': './lib/*.ts'}
    if r.random() < 0.5:
        scoped_json['type'] = r.choice(['module', 'commonjs'])
    files[scoped + '/package.json'] = json.dumps(scoped_json)

    # packages workspace / monorepo
    for pname in ['a', 'b', 'shared', 'linked']:
        root = '/packages/' + pname
        add_dir(root)
        add_file(root + '/index.ts', '')
        add_file(root + '/index.js', '')
        add_file(root + '/src/main.ts', '')
        add_file(root + '/src/util.ts', '')
        add_file(root + '/lib/util.ts', '')
        add_file(root + '/lib/util.js', '')
        add_file(root + '/dist/main.d.ts', '')
        add_file(root + '/types/main.d.ts', '')
        pj = {'name': '@repo/' + pname, 'version': '1.0.0'}
        if r.random() < 0.5:
            pj['type'] = r.choice(['module', 'commonjs'])
        if r.random() < 0.6:
            pj['main'] = r.choice(['index.js', 'src/main.ts'])
        if r.random() < 0.6:
            pj['types'] = r.choice(['index.ts', 'dist/main.d.ts', 'types/main.d.ts'])
        if r.random() < 0.4:
            pj['exports'] = {'.': {'types': './dist/main.d.ts', 'default': './index.js'},
                             './src/*': './src/*.ts', './lib/*': './lib/*.js'}
        if r.random() < 0.4:
            pj['imports'] = {'#util': './src/util.ts', '#lib/*': './lib/*'}
        if r.random() < 0.3:
            pj['typesVersions'] = {'*': {'lib/*': ['lib/*']}}
        files[root + '/package.json'] = json.dumps(pj)

    # extra fixture files for index collisions, @types, and direct node_modules files
    add_file('/src/lib.ts', '')
    add_file('/src/lib/index.ts', '')
    add_file('/generated/lib.ts', '')
    add_file('/generated/lib/index.ts', '')
    add_file('/node_modules/direct.ts', '')
    add_file('/node_modules/@types/foo/index.d.ts', '')
    add_file('/node_modules/@types/foo/lib/foo.d.ts', '')
    add_file('/node_modules/@types/foo/package.json', json.dumps({'name': '@types/foo', 'types': 'index.d.ts'}))
    if r.random() < 0.5:
        add_file('/src/ünïcode/a b.ts', '')
    if r.random() < 0.3:
        add_file('/src/CaseDir/Thing.ts', '')

    # source files (always several)
    exts = ['.ts', '.tsx', '.d.ts', '.mts', '.mts', '.d.mts', '.cts', '.d.cts', '.js', '.jsx', '.mjs', '.cjs', '.json']
    src_dirs = ['/src', '/src/app', '/src/lib', '/src/features', '/generated', '/generated/app', '/lib', '/packages/a/src', '/packages/b/src', '/packages/shared/src', '/packages/linked/src']
    stems = ['main', 'index', 'util', 'helper', 'widget', 'data', 'foo', 'bar', 'thing', 'types']
    source_paths = []
    # a few files likely to be under roots/rootDirs
    add_file('/src/index.ts', '')
    add_file('/src/app/main.ts', '')
    add_file('/generated/app/main.ts', '')
    add_file('/src/lib/util.ts', '')
    add_file('/generated/lib/util.ts', '')
    for p in ['/src/index.ts', '/src/app/main.ts', '/generated/app/main.ts', '/src/lib/util.ts', '/generated/lib/util.ts']:
        source_paths.append(p)
    n_extra = r.randrange(2, 10)
    for _ in range(n_extra):
        d = r.choice(src_dirs)
        stem = r.choice(stems)
        ext = r.choice(exts)
        p = d + '/' + stem + ext
        if p in files:
            continue
        add_file(p, '' if ext != '.json' else '{}')
    all_paths = sorted(files.keys())
    source_candidates = [p for p in all_paths if not p.endswith('package.json') and not p.endswith('.json')]

    # imports for some source files: derived from actual files, sometimes resolved to a file
    import_texts = []
    for p in source_candidates:
        if r.random() < 0.35:
            n_imp = r.randrange(1, 4)
            lst = []
            for j in range(n_imp):
                if r.random() < 0.5:
                    tgt = r.choice(all_paths)
                    rel = posixpath.relpath(tgt, posixpath.dirname(p))
                    if not rel.startswith('.'):
                        rel = './' + rel
                    text = rel
                else:
                    text = r.choice([
                        'pkg', 'pkg/lib/utils', 'pkg/dist/internal/file', '@scope/other',
                        '@scope/other/lib/a', '@repo/a', '@repo/b/src/util', '#internal',
                        '#internal/foo', '#utils/util', './index', './lib', './src/main',
                        '@app/main', '@app/util', '/abs/path', 'pkg/sub/index.mts',
                    ])
                resolved = None
                if r.random() < 0.65:
                    resolved = r.choice(all_paths)
                    if not cs and r.random() < 0.4:
                        resolved = resolved.upper() if r.random() < 0.5 else resolved.lower()
                        # only keep if canonical mapping still matches an actual file
                        if resolved not in files:
                            # map case-insensitively to a real path with same lowercase
                            low = resolved.lower()
                            match = None
                            for ap in all_paths:
                                if ap.lower() == low:
                                    match = ap
                                    break
                            if match is None:
                                resolved = r.choice(all_paths)
                            else:
                                resolved = resolved if resolved.lower() == match.lower() else resolved
                mode = r.choice([0, 1, 99])
                lst.append({'text': text, 'resolved': resolved, 'mode': mode})
                import_texts.append(text)
            imports[p] = lst
        else:
            imports[p] = []

    # symlinks: directory links. targets are dirs containing at least one file.
    symlinks = []
    def existing_dir(d):
        return any(p.startswith(d + '/') for p in files)
    possible_links = [
        ('/linked-src', '/src'),
        ('/node_modules/linked', '/packages/shared'),
        ('/packages/a/node_modules/shared', '/packages/shared'),
        ('/node_modules/@repo/a', '/packages/a'),
        ('/alt/generated', '/generated'),
        ('/src/link', '/src'),
        ('/node_modules/linked', '/packages/linked'),
        ('/packages/app/node_modules/shared', '/packages/shared'),
    ]
    for link, target in possible_links:
        # in our virtual tree directories may be relative to base; paths used are absolute as given
        if existing_dir(target) and r.random() < 0.5:
            symlinks.append({'link': link, 'target': target})
            add_dir(link)

    # options: paths and paths_base_path / baseUrl / rootDirs
    if r.random() < 0.65:
        paths = []
        ps = r.sample([
            ('@app/*', ['./src/app/*']),
            ('@app/*', ['./generated/app/*']),
            ('@lib', ['./lib/index.ts']),
            ('@lib/*', ['./lib/*']),
            ('pkg-ts/*', ['./src/*.ts']),
            ('pkg-dts/*', ['./dist/*.d.ts']),
            ('@repo/*', ['./packages/*/src/main.ts']),
            ('*', ['*', 'generated/*']),
            ('#x/*', ['./src/*']),
            ('./src/*', ['./generated/*']),
            ('/abs/*', ['/src/*']),
        ], r.randrange(1, 4))
        for k, vals in ps:
            paths.append({'key': k, 'values': vals})
        opts['paths'] = paths
        if r.random() < 0.7:
            opts['paths_base_path'] = r.choice(['/', '/packages/a', '/src', '/'])
        if r.random() < 0.4:
            opts['base_url'] = r.choice(['/', '/src', '/packages/a'])
        if r.random() < 0.25:
            opts['config_file_path'] = r.choice(['/tsconfig.json', '/packages/a/tsconfig.json', '/src/tsconfig.json'])
        if r.random() < 0.4:
            opts['root_dirs'] = r.choice([
                ['/src', '/generated'],
                ['/src/app', '/generated/app'],
                ['/src', '/generated'],
                ['/src', '/generated', '/packages/a/src'],
            ])
    if r.random() < 0.25:
        opts['out_dir'] = r.choice(['/dist', '/dist', '/packages/a/dist'])
        if r.random() < 0.5:
            opts['declaration_dir'] = r.choice(['/types', '/types'])

    # source files list with imports metadata
    file_entries = []
    for p in all_paths:
        text = files[p]
        file_entries.append({
            'path': p,
            'text_hex': phex(text),
            'imports': imports.get(p, []),
            'is_js': p.endswith(('.js', '.jsx', '.mjs', '.cjs')),
        })
    # ensure source_candidates all are in file entries (yes)

    # pairs: mix all pairs for small sets and random pairs otherwise
    pairs = []
    n_pairs = r.randrange(8, 24)
    if len(source_candidates) <= 8 and r.random() < 0.5:
        cand_pairs = [(a, b) for a in source_candidates for b in source_candidates]
        r.shuffle(cand_pairs)
        cand_pairs = cand_pairs[:n_pairs]
    else:
        cand_pairs = []
        for _ in range(n_pairs):
            cand_pairs.append((r.choice(source_candidates), r.choice(source_candidates)))
    # correlated pairs: existing imports, rootDirs, paths mappings, symlinks, collisions
    extra_pairs = []
    for imp in source_candidates:
        for entry in imports.get(imp, []):
            rt = entry.get('resolved')
            if rt and r.random() < 0.25:
                extra_pairs.append((imp, rt))
    if len(opts.get('root_dirs') or []) >= 2:
        rd = opts['root_dirs']
        for _ in range(3):
            # files in first root to files in second with same relative suffix if any
            a = [p for p in source_candidates if p.startswith(rd[0].rstrip('/') + '/')]
            if a:
                chosen = r.choice(a)
                rel = chosen[len(rd[0].rstrip('/')):]
                for other in rd[1:]:
                    cand = other.rstrip('/') + rel
                    if cand in files:
                        extra_pairs.append((chosen, cand))
                        extra_pairs.append((cand, chosen))
    for _ in range(3):
        imp = r.choice(source_candidates)
        tgt = r.choice(source_candidates)
        if 'linked' in tgt or 'shared' in tgt or 'shared' in imp or '@types/foo' in tgt or '@types/foo' in imp or 'lib' in tgt:
            extra_pairs.append((imp, tgt))
    extra_pairs.extend([
        ('/src/app/main.ts', '/src/lib/index.ts'),
        ('/generated/app/main.ts', '/generated/lib/index.ts'),
        ('/src/index.ts', '/node_modules/@types/foo/index.d.ts'),
        ('/packages/a/src/main.ts', '/packages/shared/index.ts'),
        ('/packages/a/src/main.ts', '/packages/shared/src/util.ts'),
        ('/src/index.ts', '/node_modules/direct.ts'),
        ('/src/index.ts', '/src/ünïcode/a b.ts'),
    ])
    for imp, tgt in extra_pairs:
        if imp in files and tgt in files:
            cand_pairs.append((imp, tgt))
    cand_pairs = cand_pairs[:max(n_pairs, min(len(cand_pairs), 28))]
    for imp, tgt in cand_pairs:
        excl = []
        if r.random() < 0.3:
            pool = ['^pkg', 'node_modules', '\\.test', '/^@scope/i', '#internal', '^@app/', 'utils$', '/INDEX\\.MJS$/', '^\\\\./', 'oops(', '/UTILS/i', '^/']
            for _ in range(r.randrange(1, 3)):
                pat = r.choice(pool)
                if pat not in excl:
                    excl.append(pat)
        pairs.append({
            'importing': imp,
            'target': tgt,
            'relative_pref': r.randrange(0, 5),
            'ending_pref': r.randrange(0, 5),
            'override_import_mode': r.choice([0, 1, 99]),
            'for_auto_imports': r.random() < 0.25,
            'exclude_regexes': excl,
        })
    return {
        'id': cid,
        'base': '/',
        'common_source_directory': '/',
        'case_sensitive': cs,
        'files': file_entries,
        'symlinks': symlinks,
        'options': opts,
        'pairs': pairs,
    }

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('count', type=int)
    ap.add_argument('out')
    ap.add_argument('--seed', type=int, default=1)
    args = ap.parse_args()
    r = random.Random(args.seed)
    total = 0
    cid = 0
    with open(args.out, 'w', encoding='utf-8') as f:
        while total < args.count:
            c = make_case(r, cid, cid)
            total += len(c['pairs'])
            cid += 1
            f.write(json.dumps(c, separators=(',', ':')))
            f.write('\n')
    print(f'wrote {total} pairs in {cid} trees to {args.out}')

if __name__ == '__main__':
    main()
