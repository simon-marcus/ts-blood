// Oracle for differential checks against the Go implementation.
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math/rand"
	"regexp"
	"os"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfsmatch"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: oracle gen|run basic|extensions|... [args]")
		os.Exit(2)
	}
	cmd, suite := os.Args[1], os.Args[2]
	switch cmd {
	case "gen":
		gen(suite, os.Args[3:])
	case "run":
		run(suite)
	default:
		fmt.Fprintln(os.Stderr, "unknown command", cmd)
		os.Exit(2)
	}
}

func gen(suite string, args []string) {
	count, seed := 1000, int64(1)
	if len(args) >= 1 {
		count, _ = strconv.Atoi(args[0])
	}
	if len(args) >= 2 {
		seed, _ = strconv.ParseInt(args[1], 10, 64)
	}
	r := rand.New(rand.NewSource(seed))
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	switch suite {
	case "basic":
		for i := 0; i < count; i++ {
			p := randPath(r)
			dir := randDir(r)
			second := randPath(r)
			cs := "0"
			if r.Intn(2) == 0 {
				cs = "1"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", hx(p), hx(dir), hx(second), cs)
		}
	case "ext":
		for i := 0; i < count; i++ {
			p := randExtPath(r)
			second := randExt(r)
			cs := "0"
			if r.Intn(2) == 0 { cs = "1" }
			fmt.Fprintf(w, "%s\t%s\t%s\n", hx(p), hx(second), cs)
		}
	case "dyn":
		for i := 0; i < count; i++ {
			p := randDynPath(r)
			second := randDynSegment(r)
			fmt.Fprintf(w, "%s\t%s\n", hx(p), hx(second))
		}
	case "relative":
		for i := 0; i < count; i++ {
			dir := randNormRooted(r, false)
			if _, ok := tspath.TryRootedPathFromNormalized(dir); !ok || dir == "" { dir = "/" }
			to := randFileRooted(r)
			files := []string{to}
			if r.Intn(2) == 0 { files = append(files, randFileRooted(r)) }
			if r.Intn(2) == 0 { files = append(files, randFileRooted(r)) }
			cs := "0"
			if r.Intn(2) == 0 { cs = "1" }
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", hx(dir), hx(to), hx(strings.Join(files, "\x00")), cs)
		}
	case "key":
		for i := 0; i < count; i++ {
			p := randNormRooted(r, false)
			for {
				if _, ok := tspath.TryPathKeyFromCanonical(p); ok && p != "" { break }
				p = randNormRooted(r, false)
			}
			second := randNormRooted(r, false)
			for {
				if _, ok := tspath.TryPathKeyFromCanonical(second); ok && second != "" { break }
				second = randNormRooted(r, false)
			}
			fmt.Fprintf(w, "%s\t%s\n", hx(p), hx(second))
		}
	case "lower":
		for i := 0; i < count; i++ {
			a := randUnicode(r)
			b := randUnicodeA(r, a)
			fmt.Fprintf(w, "%s\t%s\n", hx(a), hx(b))
		}
	case "vfsmatch":
		for i := 0; i < count; i++ {
			cs := "0"
			if r.Intn(2) == 0 { cs = "1" }
			depth := 0
			if r.Intn(3) == 0 { depth = 1 + r.Intn(4) }
			exts := pickList(r, extLists)
			excludes := pickPatterns(r, excludePool)
			includes := pickPatterns(r, includePool)
			root := "/root"
			if r.Intn(4) == 0 { root = "/root/src" }
			files, links := randTree(r, root)
			var linkSpecs []string
			for link, target := range links {
				linkSpecs = append(linkSpecs, link+"\x01"+target)
			}
			sortStrings(linkSpecs)
			fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
				cs, depth,
				hx(strings.Join(exts, "\x00")),
				hx(strings.Join(excludes, "\x00")),
				hx(strings.Join(includes, "\x00")),
				hx(strings.Join(files, "\x00")),
				hx(strings.Join(linkSpecs, "\x00")),
				hx(root))
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown gen suite", suite)
		os.Exit(2)
	}
}

var extLists = [][]string{{".ts"}, {".ts", ".tsx", ".d.ts"}, {".js"}, {".js", ".jsx"}, {}, {".ts", ".d.ts"}}
var includePool = []string{"**/*", "**/*.ts", "*.ts", "src/**/*", "a/*.ts", "node_modules", "**/a.ts", "a", "sub", "**/x/**/*", "*.min.js"}
var excludePool = []string{"**/b.ts", "node_modules", "**/node_modules/**", "a/sub", "*.min.js", "**/.hidden/**", "b", "src/skip"}

func pickList(r *rand.Rand, lists [][]string) []string {
	return lists[r.Intn(len(lists))]
}

func pickPatterns(r *rand.Rand, pool []string) []string {
	n := r.Intn(3)
	if n == 0 { return nil }
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		p := pool[r.Intn(len(pool))]
		dup := false
		for _, x := range out { if x == p { dup = true } }
		if !dup { out = append(out, p) }
	}
	return out
}

var treeDirs = []string{"", "a", "b", "a/sub", "x", "x/y", "node_modules", "src", "src/a", "src/sub", "sub", ".hidden", "a/sub/x"}
var treeFiles = []string{"a.ts", "b.ts", "a.d.ts", "c.js", "D.MIN.js", "a.tsx", "é.ts", "x.min.js", "node_modules.ts", "sub/a.ts"}

func randTree(r *rand.Rand, root string) ([]string, map[string]string) {
	files := map[string]bool{}
	links := map[string]string{}
	n := 2 + r.Intn(10)
	for i := 0; i < n; i++ {
		dir := treeDirs[r.Intn(len(treeDirs))]
		file := treeFiles[r.Intn(len(treeFiles))]
		p := root
		if dir != "" { p += "/" + dir }
		p += "/" + file
		files[p] = true
	}
	if r.Intn(3) == 0 {
		if _, ok := files[root+"/a"]; !ok {
			// add a dir symlink to root itself under a missing name
			links[root+"/loop"] = root
		}
	}
	var out []string
	for p := range files { out = append(out, p) }
	sortStrings(out)
	return out, links
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func run(suite string) {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	switch suite {
	case "basic":
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				continue
			}
			f := strings.Split(line, "\t")
			p, dir, second := uhx(f[0]), uhx(f[1]), uhx(f[2])
			cs := tspath.CaseInsensitive
			if f[3] == "1" {
				cs = tspath.CaseSensitive
			}
			out := []string{
				hx(tspath.NormalizeSlashes(p)),
				strconv.Itoa(tspath.GetEncodedRootLength(p)),
				strconv.Itoa(tspath.GetRootLength(p)),
				b(tspath.IsUrl(p)),
				b(tspath.IsRootedDiskPath(p)),
				b(tspath.PathIsAbsolute(p)),
				b(tspath.PathIsRelative(p)),
				b(hasRelativePathSegment(p)),
				hx(tspath.GetDirectoryPath(p)),
				hx(tspath.GetBaseFileName(p)),
				hx(tspath.GetAnyExtensionFromPath(p, nil, tspath.CaseSensitive)),
				hx(tspath.RemoveAnyFileExtension(p)),
				hx(tspath.NormalizePath(p)),
				hx(tspath.GetNormalizedAbsolutePath(p, tspath.RootedDirectoryPath(dir))),
				hx(tspath.CombinePaths(p, second)),
				hx(tspath.ResolvePath(p, second)),
				hx(strings.Join(tspath.GetPathComponents(p), "\x00")),
				hx(tspath.ToFileNameLowerCase(p)),
				optString(tspath.TryRootedPathFromAbsolute(p)),
				optString(tspath.TryRootedPathFromNormalized(p)),
				optKey(tspath.TryPathKeyFromCanonical(p)),
				hx(tspath.GetLongestExtensionFromPath(p, []string{".js", ".ts", ".d.ts", ".mjs"}, cs)),
				optSuffix(cs.TrimPrefix(p, second)),
				strconv.Itoa(tspath.ComparePaths(p, second, cs)),
				b(tspath.ContainsPath(p, second, cs)),
				b(tspath.StartsWithDirectory(p, second, cs)),
			}
			// path key parent/contains when canonical
			if k, ok := tspath.TryPathKeyFromCanonical(p); ok {
				out = append(out, hx(k.Parent().AsString()))
			} else {
				out = append(out, "-")
			}
			if kp, ok := tspath.TryPathKeyFromCanonical(p); ok {
				if kc, ok2 := tspath.TryPathKeyFromCanonical(second); ok2 {
					out = append(out, b(kp.ContainsPath(kc)))
				} else {
					out = append(out, "-")
				}
			} else {
				out = append(out, "-")
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "ext":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			p, second := uhx(f[0]), uhx(f[1])
			cs := tspath.CaseInsensitive
			if f[2] == "1" { cs = tspath.CaseSensitive }
			exts := []string{".ts", ".d.ts", ".js", ".mjs"}
			out := []string{
				hx(tspath.RemoveFileExtension(p)),
				hx(tspath.RemoveAnyFileExtension(p)),
				hx(tspath.TryGetExtensionFromPath(p)),
				hx(tspath.TryExtractTSExtension(p)),
				b(tspath.HasTSFileExtension(p)),
				b(tspath.HasImplementationTSFileExtension(p)),
				b(tspath.HasJSFileExtension(p)),
				b(tspath.HasJSONFileExtension(p)),
				b(tspath.IsDeclarationFileName(p)),
				hx(tspath.GetDeclarationFileExtension(p)),
				hx(tspath.GetDeclarationEmitExtensionForPath(p)),
				hx(tspath.ChangeExtension(p, second)),
				hx(tspath.ChangeFullExtension(p, second)),
				hx(tspath.ChangeAnyExtension(p, second, exts, cs)),
				hx(strings.Join(tspath.GetPossibleOriginalInputExtensionForExtension(p), "\x00")),
				b(tspath.ExtensionIsTs(p)),
				b(tspath.FileExtensionIs(p, second)),
				b(tspath.ExtensionIsOneOf(p, exts)),
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "dyn":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			p, second := uhx(f[0]), uhx(f[1])
			out := []string{
				hx(tspath.EncodeDynamicURIPath(p)),
				hx(tspath.EncodeDynamicURIDirectoryPath(p)),
				hx(tspath.EncodeDynamicURIPathWithSuffix(p, second)),
				hx(tspath.EncodeDynamicRelativeURIPath(p)),
				hx(tspath.EncodeDynamicRelativeURIDirectoryPath(p)),
				hx(tspath.EncodeDynamicModuleSpecifier(p)),
				hx(tspath.EncodeDynamicDirectorySpecifier(p)),
				hx(tspath.EncodeDynamicLogicalModuleSpecifier(p)),
				hx(tspath.DecodeDynamicURIPath(p)),
				optStr2(tspath.TryDecodeDynamicURIPath(p)),
				optStr2(tspath.DecodeDynamicURIPathForDisk(p)),
				hx(tspath.EncodeDynamicURINoPath(p)),
				hx(tspath.ForceEncodeDynamicURIPathSegment(p, true)),
				hx(tspath.ForceEncodeDynamicURIPathSegment(p, false)),
				hx(tspath.DecodeDynamicURIPathSegment(p)),
				optStr2(tspath.TryDecodeDynamicURIPathSegment(p)),
				hx(tspath.DynamicURIPathToModuleSpecifier(p)),
				b(tspath.IsEncodedDynamicFileName(p)),
				optStr2(tspath.DecodeDynamicURINoPath(p)),
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "relative":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			dir, to := uhx(f[0]), uhx(f[1])
			files := strings.Split(uhx(f[2]), "\x00")
			cs := tspath.CaseInsensitive
			if f[3] == "1" { cs = tspath.CaseSensitive }
			rd := tspath.RootedDirectoryPathFromNormalized(dir)
			rf := tspath.RootedFilePathFromNormalized(to)
			rel1, ok1 := cs.RelativePathFromDirectory(rd, rf)
			rel2, ok2 := cs.RelativePathFromFile(rf, rf)
			rel3, ok3 := cs.RelativePathFromPath(rd, rf.AsPath())
			rel4, ok4 := cs.RelativeFilePathFromDirectory(rd, rf)
			rel5, ok5 := cs.RelativePathWithinDirectory(rd, rf.AsPath())
			out := []string{
				optStr2(string(rel1), ok1),
				optStr2(string(rel2), ok2),
				optStr2(string(rel3), ok3),
				optStr2(string(rel4), ok4),
				optStr2(string(rel5), ok5),
				hx(string(cs.RelativePathFromRelativeDirectory(tspath.RelativePath(dir), tspath.RelativePath(to)))),
				strconv.Itoa(cs.CompareFilePaths(rf, rf)),
				strconv.Itoa(cs.ComparePaths(rd.AsPath(), rf.AsPath())),
				b(cs.ContainsFilePath(rd, rf)),
				b(cs.ContainsPath(rd, rf.AsPath())),
				b(cs.StartsWithDirectory(rf, rd)),
				hx(cs.CommonDirectoryOfFiles(func() []tspath.RootedFilePath {
					fs := make([]tspath.RootedFilePath, 0, len(files))
					for _, x := range files { fs = append(fs, tspath.ToRootedFilePath(x, rd)) }
					return fs
				}()).AsString()),
				strconv.Itoa(cs.CompareFileNameStems(rf.RemoveFileExtension(), rf.RemoveFileExtension())),
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "key":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			p, second := uhx(f[0]), uhx(f[1])
			k := tspath.PathKeyFromCanonical(p)
			k2 := tspath.PathKeyFromCanonical(second)
			out := []string{
				hx(k.AsString()),
				hx(k.Parent().AsString()),
				hx(k.RemoveTrailingDirectorySeparator().AsString()),
				hx(k.Extension()),
				b(k.ExtensionIsOneOf([]string{".ts", ".d.ts"})),
				b(k.HasJSFileExtension()),
				hx(k.BaseName()),
				b(k.IsDynamic()),
				hx(k.CaseInsensitiveKey().AsString()),
				hx(k.AppendCanonicalComponent("x").AsString()),
				hx(k.AppendCanonicalSuffix(".x").AsString()),
				b(k.ContainsPath(k2)),
				b(k.ContainsLowercaseDirectorySequence("/node_modules/")),
				hx(tspath.CaseInsensitive.PathKey(tspath.RootedPath(k.AsString())).AsString()),
			}
			// split at last component name
			base := k.BaseName()
			if base == "" || base == "." || base == ".." || strings.ContainsAny(base, "/\\") || base == "?" {
				out = append(out, "-")
			} else {
				if before, through, ok := k.SplitAtCanonicalComponent(base); ok {
					out = append(out, hx(before.AsString())+","+hx(through.AsString()))
				} else { out = append(out, "-") }
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "lower":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			a, bb := uhx(f[0]), uhx(f[1])
			out := []string{
				hx(tspath.ToFileNameLowerCase(a)),
				hx(tspath.CaseInsensitive.Canonicalize(a)),
				boolStr(tspath.CaseInsensitive.GetComparer()(a, bb) == 0),
				strconv.Itoa(tspath.CaseInsensitive.GetComparer()(a, bb)),
				func() string {
					r, ok := tspath.CaseInsensitive.TrimPrefix(a, bb)
					if !ok { return "0" }
					return "1:" + hx(r)
				}(),
				hx(tspath.NormalizePath(a)),
				hx(tspath.ToFileNameLowerCase(bb)),
			}
			fmt.Fprintln(w, strings.Join(out, "\t"))
		}
	case "vfsmatch":
		for sc.Scan() {
			line := sc.Text()
			if line == "" { continue }
			f := strings.Split(line, "\t")
			ci := f[0] == "1"
			depth := 0
			fmt.Sscanf(f[1], "%d", &depth)
			exts := splitNul(uhx(f[2]))
			excludes := splitNul(uhx(f[3]))
			includes := splitNul(uhx(f[4]))
			files := splitNul(uhx(f[5]))
			linkSpecs := splitNul(uhx(f[6]))
			root := uhx(f[7])
			m := map[string]any{}
			for _, p := range files { m[p] = "" }
			for _, spec := range linkSpecs {
				parts := strings.SplitN(spec, "\x01", 2)
				if len(parts) == 2 { m[parts[0]] = vfstest.Symlink(parts[1]) }
			}
			cs := tspath.CaseInsensitive
			if ci { cs = tspath.CaseSensitive }
			host := vfstest.FromMap(m, cs)
			d := depth
			if d == 0 { d = vfsmatch.UnlimitedDepth }
			got := vfsmatch.ReadDirectorySingleThreaded(host, tspath.RootedDirectoryPathFromNormalized(root), exts, excludes, includes, d)
			strs := make([]string, len(got))
			for i, g := range got { strs[i] = g.AsString() }
			fmt.Fprintln(w, hx(strings.Join(strs, "\x00")))
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown run suite", suite)
		os.Exit(2)
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
}

func hx(s string) string { return hex.EncodeToString([]byte(s)) }
func uhx(s string) string {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func b(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
func optString(v tspath.RootedPath, ok bool) string {
	if !ok {
		return "0"
	}
	return "1:" + hx(string(v))
}
func hasRelativePathSegment(p string) bool {
	return relativePathSegmentRegExp.MatchString(p)
}
var relativePathSegmentRegExp = regexp.MustCompile(`//|(?:^|/)\.\.?(?:$|/)`)
func opt(v string, ok bool) string {
	if !ok {
		return "0"
	}
	return "1:" + hx(v)
}
func optKey(v tspath.PathKey, ok bool) string {
	if !ok {
		return "0"
	}
	return "1:" + hx(v.AsString())
}
func optSuffix(v string, ok bool) string {
	if !ok {
		return "0"
	}
	return "1:" + hx(v)
}

var segs = []string{"", ".", "..", "a", "B", "node_modules", ".git", "file.ts", "foo.d.ts", "x y", "é", "İ", "ß", "a..b", "c:", "?", "#", "~ts-uri-escape~", "^", "file://", "//server", "C:", "x%3a", "a.ts", "b.tsx", ".hidden", "d.mts", "e.d.cts"}
var roots = []string{"", "/", "//server/", "//server/share/", "c:/", "C:\\", "file:///", "file:///c:/", "http://server/", "http://server/base/", "file://server/", "^/untitled/ts-nul-authority/", "^/~ts-uri~/custom/authority/", "a:/", "./", "../", "\\", "/./", "/../"}
var seps = []string{"/", "/", "/", "\\", "//", "/./", "/../"}

func randPath(r *rand.Rand) string {
	var sb strings.Builder
	if r.Intn(4) != 0 {
		sb.WriteString(roots[r.Intn(len(roots))])
	}
	n := r.Intn(6)
	for i := 0; i < n; i++ {
		if i > 0 || r.Intn(3) == 0 {
			sb.WriteString(seps[r.Intn(len(seps))])
		}
		sb.WriteString(segs[r.Intn(len(segs))])
	}
	if r.Intn(6) == 0 {
		sb.WriteString("/")
	}
	if r.Intn(40) == 0 {
		sb.WriteString("?q")
	}
	if r.Intn(60) == 0 {
		sb.WriteString("#f")
	}
	return sb.String()
}

var dirs = []string{"", "/", "/project", "/a/b/c", "c:/x", "//server/share", "file:///c:/a", "http://server/base", "^/~ts-uri~/custom/authority", "/é/İ"}

func randDir(r *rand.Rand) string {
	if r.Intn(3) == 0 {
		return randPath(r)
	}
	return dirs[r.Intn(len(dirs))]
}

func optStr2(v string, ok bool) string {
	if !ok { return "0" }
	return "1:" + hx(v)
}

var extPool = []string{"", ".ts", ".tsx", ".d.ts", ".d.mts", ".d.cts", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".json", ".d.foo.ts", ".d.", "ts", ".vue", ".MIN.js", "."}
var extBase = []string{"a", "file", "foo.d", "x.min", "a..b", "é", "İ", "dir/file", "dir.ts/file", "x?q", "x#f", "/", ".", "..", ""}

func randExt(r *rand.Rand) string {
	return extPool[r.Intn(len(extPool))]
}

func randExtPath(r *rand.Rand) string {
	if r.Intn(4) == 0 { return randPath(r) }
	base := extBase[r.Intn(len(extBase))]
	ext := extPool[r.Intn(len(extPool))]
	prefix := roots[r.Intn(len(roots))]
	return prefix + base + ext
}

var dynSegs = []string{"", ".", "..", "a", "file.ts", "é", "İ", "ß", "a\\b", "~ts-uri-escape~41~", "~ts-uri-spec~41~", "~ts-uri-no-path~", "x%3a", "foo.d.ts", "a~b", "~", "?q", "#f"}
var dynRoots = []string{"", "/", "c:/", "file:///", "http://server/", "^/~ts-uri~/custom/authority/", "//server/", "^/untitled/ts-nul-authority/"}
var dynSeps = []string{"/", "/", "\\"}

func randDynPath(r *rand.Rand) string {
	var sb strings.Builder
	if r.Intn(3) != 0 { sb.WriteString(dynRoots[r.Intn(len(dynRoots))]) }
	n := 1 + r.Intn(5)
	for i := 0; i < n; i++ {
		if i > 0 { sb.WriteString(dynSeps[r.Intn(len(dynSeps))]) }
		sb.WriteString(dynSegs[r.Intn(len(dynSegs))])
	}
	if r.Intn(5) == 0 { sb.WriteString("/") }
	return sb.String()
}

func randDynSegment(r *rand.Rand) string {
	if r.Intn(2) == 0 { return dynSegs[r.Intn(len(dynSegs))] }
	return fmt.Sprintf("s%d", r.Intn(100))
}

var normRoots = []string{"/", "/project", "c:/", "c:/a/b", "//server/share", "file:///c:/a", "http://server/base", "^/~ts-uri~/custom/authority", "/é/İ", "/Node_Modules"}
var normSegs = []string{"a", "b.ts", "foo.d.ts", "node_modules", ".hidden", "é", "İ", "x y", "a..b", "src", "lib", "%41", "?"}

func randFileRooted(r *rand.Rand) string {
	for {
		s := randNormRooted(r, false)
		if s == "" { continue }
		if _, ok := tspath.TryRootedPathFromNormalized(s); !ok { continue }
		if len(tspath.GetPathComponents(s)) < 2 { continue }
		return s
	}
}

func randNormRooted(r *rand.Rand, dir bool) string {
	if r.Intn(6) == 0 { return "" }
	root := normRoots[r.Intn(len(normRoots))]
	s := root
	n := r.Intn(5)
	for i := 0; i < n; i++ {
		if !strings.HasSuffix(s, "/") { s += "/" }
		s += normSegs[r.Intn(len(normSegs))]
	}
	if dir && !strings.HasSuffix(s, "/") && r.Intn(2) == 0 { s += "/" }
	// RootedDirectoryPathFromNormalized rejects trailing slash on non-root paths; strip it.
	if !dir || (s != "/" && !strings.HasSuffix(s, "/")) {
		// keep normalized invariant by not adding trailing slash
	}
	if strings.HasSuffix(s, "/") && s != "/" { s = strings.TrimSuffix(s, "/") }
	return s
}

var uniScalars = []rune{'a', 'A', 'z', 'Z', 'k', 'K', 0x212A, 0x017F, 's', 'S', 0x0130, 0x0131, 0x00DF, 0x00E9, 0x00C9, 0x03B1, 0x0391, 0x03C2, 0x03C3, 0x03A3, '/', '.', '_', '-', '0'}

func randUnicode(r *rand.Rand) string {
	n := r.Intn(8)
	var sb strings.Builder
	for i := 0; i < n; i++ { sb.WriteRune(uniScalars[r.Intn(len(uniScalars))]) }
	return sb.String()
}
func randUnicodeA(r *rand.Rand, a string) string {
	switch r.Intn(4) {
	case 0: return a
	case 1: return strings.ToLower(a)
	case 2: return strings.ToUpper(a)
	default: return randUnicode(r)
	}
}

func boolStr(v bool) string { if v { return "1" }; return "0" }

func splitNul(s string) []string {
	if s == "" { return nil }
	return strings.Split(s, "\x00")
}
