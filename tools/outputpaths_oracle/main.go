// Differential oracle for internal/outputpaths against emit.sourcemap output paths.
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/contentmapper"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/outputpaths"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: oracle gen|run suite [args]")
		os.Exit(2)
	}
	cmd, suite := os.Args[1], os.Args[2]
	if suite != "paths" {
		fmt.Fprintln(os.Stderr, "unknown suite", suite)
		os.Exit(2)
	}
	switch cmd {
	case "gen":
		gen(os.Args[3:])
	case "run":
		run()
	default:
		fmt.Fprintln(os.Stderr, "unknown command", cmd)
		os.Exit(2)
	}
}

type host struct {
	common   tspath.RootedDirectoryPath
	exts     []string
	rewrites []tspath.ExtensionRewrite
	cs       tspath.CaseSensitivity
}

func (h host) CommonSourceDirectory() tspath.RootedDirectoryPath { return h.common }
func (h host) ContentMapperExtensionForFileName(fileName tspath.RootedFilePath) string {
	return fileName.LongestExtension(h.exts, h.cs)
}
func (h host) ContentMapperExtensionRewrites() []tspath.ExtensionRewrite { return h.rewrites }
func (h host) CaseSensitivity() tspath.CaseSensitivity                { return h.cs }

func hx(s string) string { return hex.EncodeToString([]byte(s)) }
func uhx(s string) string {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func tri(v string) core.Tristate {
	n, _ := strconv.Atoi(v)
	return core.Tristate(n)
}
func tf(v string) bool { return v == "1" }

var dirPool = []string{
	"/", "/a", "/a/b", "/src", "/src/sub", "/Project", "/PROJECT/src",
	"c:/src", "c:/", "d:/proj/lib", "//server/share/src",
	"file:///proj/src", "file://server/proj/src", "http://server/proj/src",
	"/repo/\u212A", "/space dir/src", "/dot.dir/src", "/a-b_c/d.e",
}

var filePool = []string{
	"a.ts", "b.tsx", "c.d.ts", "d.js", "e.jsx", "f.mjs", "g.mts", "h.cjs", "i.cts",
	"j.json", "k.css", "Widget.Y.Z", "l.y.z", ".ts", "..ts", "...ts", ".d.ts",
	".mts", ".css", "main.d.mts", "é.ts", "A.B.C", "x.d.y.z.ts", "tsconfig.json",
	"..json", ".json", "file.d.ts", "file.test.ts", "file.config.json",
}

var extPool = []string{".css", ".y.z", ".mjs", ".ts", ".d.ts", ".Z", ".d.mts"}

type rw struct {
	source, target string
	runtime        bool
}

var rwPool = []rw{
	{".y.z", ".mjs", false},
	{".css", ".mjs", false},
	{".Y.Z", ".MJS", true},
	{".ts", ".js", false},
	{".mjs", ".mjs", false},
	{".d.ts", ".d.mts", true},
	{".z", ".y", false},
}

func pickDir(r *rand.Rand) string { return dirPool[r.Intn(len(dirPool))] }

func fileIn(r *rand.Rand, dir string) string {
	name := filePool[r.Intn(len(filePool))]
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

func pickExts(r *rand.Rand) []string {
	n := r.Intn(4)
	if n == 0 {
		return nil
	}
	out := make([]string, 0, n)
	seen := map[string]bool{}
	for len(out) < n {
		e := extPool[r.Intn(len(extPool))]
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}

func pickRewrites(r *rand.Rand) []rw {
	n := r.Intn(4)
	out := make([]rw, 0, n)
	for i := 0; i < n; i++ {
		w := rwPool[r.Intn(len(rwPool))]
		dup := false
		for _, x := range out {
			if x.source == w.source {
				dup = true
			}
		}
		if !dup {
			out = append(out, w)
		}
	}
	return out
}

func encRewrites(rewrites []rw) string {
	var b strings.Builder
	for i, w := range rewrites {
		if i > 0 {
			b.WriteByte(0)
		}
		b.WriteString(w.source)
		b.WriteString("\x01")
		b.WriteString(w.target)
		b.WriteString("\x01")
		if w.runtime {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
	}
	return b.String()
}

func decRewrites(s string) []tspath.ExtensionRewrite {
	if s == "" {
		return nil
	}
	var out []tspath.ExtensionRewrite
	for _, part := range strings.Split(s, "\x00") {
		f := strings.Split(part, "\x01")
		runtime := len(f) > 2 && f[2] == "1"
		out = append(out, tspath.ExtensionRewrite{Source: f[0], Target: f[1], Runtime: runtime})
	}
	return out
}

func encResultRewrites(rewrites []tspath.ExtensionRewrite) string {
	var b strings.Builder
	for i, w := range rewrites {
		if i > 0 {
			b.WriteByte(0)
		}
		b.WriteString(w.Source)
		b.WriteString("\x01")
		b.WriteString(w.Target)
		b.WriteString("\x01")
		if w.Runtime {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
	}
	return b.String()
}

func gen(args []string) {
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
	for i := 0; i < count; i++ {
		cs := "0"
		if r.Intn(2) == 0 {
			cs = "1"
		}
		common := pickDir(r)
		exts := pickExts(r)
		rewrites := pickRewrites(r)

		rootDir := ""
		if r.Intn(3) != 0 {
			rootDir = pickDir(r)
		}
		outDir := ""
		if r.Intn(2) != 0 {
			outDir = pickDir(r)
		}
		declDir := ""
		if r.Intn(3) == 0 {
			declDir = pickDir(r)
		}
		configFile := ""
		if r.Intn(2) == 0 {
			configFile = fileIn(r, pickDir(r))
			if strings.HasSuffix(configFile, "/") {
				configFile += "tsconfig.json"
			}
		}
		buildInfo := ""
		if r.Intn(4) == 0 {
			buildInfo = fileIn(r, pickDir(r))
		}
		jsx := r.Intn(6)
		emitDeclOnly := r.Intn(3)
		decl := r.Intn(3)
		composite := r.Intn(3)
		declMap := r.Intn(3)
		sourceMap := r.Intn(3)
		inlineMap := r.Intn(3)
		incremental := r.Intn(3)
		build := r.Intn(3)

		fileName := fileIn(r, pickDir(r))
		isJson := "0"
		if r.Intn(4) == 0 {
			isJson = "1"
		}
		contentMapper := ""
		if r.Intn(2) == 0 {
			contentMapper = extPool[r.Intn(len(extPool))]
		}
		forceDts, forceJs, forceDeclMap := r.Intn(2), r.Intn(2), r.Intn(2)
		newDir := pickDir(r)
		nf := r.Intn(4)
		files := make([]string, 0, nf)
		for j := 0; j < nf; j++ {
			files = append(files, fileIn(r, pickDir(r)))
		}
		currentDir := pickDir(r)
		check := r.Intn(2)

		fields := []string{
			cs, hx(common), hx(strings.Join(exts, "\x00")), hx(encRewrites(rewrites)),
			hx(rootDir), hx(outDir), hx(declDir), hx(configFile), hx(buildInfo),
			strconv.Itoa(jsx),
			strconv.Itoa(emitDeclOnly), strconv.Itoa(decl), strconv.Itoa(composite),
			strconv.Itoa(declMap), strconv.Itoa(sourceMap), strconv.Itoa(inlineMap),
			strconv.Itoa(incremental), strconv.Itoa(build),
			hx(fileName), isJson, hx(contentMapper),
			strconv.Itoa(forceDts), strconv.Itoa(forceJs), strconv.Itoa(forceDeclMap),
			hx(newDir), hx(strings.Join(files, "\x00")), hx(currentDir),
			strconv.Itoa(check),
		}
		fmt.Fprintln(w, strings.Join(fields, "\t"))
	}
}

func run() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		cs := tspath.CaseInsensitive
		if f[0] == "1" {
			cs = tspath.CaseSensitive
		}
		common := tspath.RootedDirectoryPath(uhx(f[1]))
		var exts []string
		if s := uhx(f[2]); s != "" {
			exts = strings.Split(s, "\x00")
		}
		rewrites := decRewrites(uhx(f[3]))
		h := host{common: common, exts: exts, rewrites: rewrites, cs: cs}
		rootDir := tspath.RootedDirectoryPath(uhx(f[4]))
		outDir := tspath.RootedDirectoryPath(uhx(f[5]))
		declDir := tspath.RootedDirectoryPath(uhx(f[6]))
		configFile := tspath.RootedFilePath(uhx(f[7]))
		buildInfo := tspath.RootedFilePath(uhx(f[8]))
		jsx, _ := strconv.Atoi(f[9])
		opts := &core.CompilerOptions{
			RootDir:            rootDir,
			OutDir:             outDir,
			DeclarationDir:     declDir,
			ConfigFilePath:     configFile,
			TsBuildInfoFile:    buildInfo,
			Jsx:                core.JsxEmit(jsx),
			EmitDeclarationOnly: tri(f[10]),
			Declaration:        tri(f[11]),
			Composite:          tri(f[12]),
			DeclarationMap:     tri(f[13]),
			SourceMap:          tri(f[14]),
			InlineSourceMap:    tri(f[15]),
			Incremental:        tri(f[16]),
			Build:              tri(f[17]),
		}
		fileName := tspath.RootedFilePath(uhx(f[18]))
		isJson := tf(f[19])
		contentMapper := uhx(f[20])
		force := outputpaths.ForceEmitPaths{Dts: tf(f[21]), Js: tf(f[22]), DeclarationMap: tf(f[23])}
		newDir := tspath.RootedDirectoryPath(uhx(f[24]))
		var files []tspath.RootedFilePath
		if s := uhx(f[25]); s != "" {
			for _, p := range strings.Split(s, "\x00") {
				files = append(files, tspath.RootedFilePath(p))
			}
		}
		currentDir := tspath.RootedDirectoryPath(uhx(f[26]))
		checkFlag := tf(f[27])

		parseOpts := ast.SourceFileParseOptions{
			FileName: fileName,
			PathKey:  tspath.CaseSensitive.PathKey(fileName.AsPath()),
		}
		kind := core.ScriptKindTS
		if isJson {
			kind = core.ScriptKindJSON
		}
		sf := parser.ParseSourceFile(parseOpts, "", kind)
		if contentMapper != "" {
			sf.SetContentMapperInfo(ast.ContentMapperSourceFileInfo{ContentMapper: contentMapper, OriginalText: ""})
		}

		computedCommon := outputpaths.GetComputedCommonSourceDirectory(files, currentDir, cs)
		var check func([]tspath.RootedFilePath, tspath.RootedDirectoryPath) bool
		if checkFlag {
			check = func(fs []tspath.RootedFilePath, root tspath.RootedDirectoryPath) bool { return true }
		}
		commonDir := outputpaths.GetCommonSourceDirectory(opts, func() []tspath.RootedFilePath { return files }, currentDir, cs, check)
		paths := outputpaths.GetOutputPathsFor(sf, opts, h, force)
		filtered := contentmapper.FilterExtensionRewrites(rewrites, contentMapper, cs)

		out := []string{
			hx(string(computedCommon)),
			hx(string(commonDir)),
			hx(string(outputpaths.GetOutputJSFileName(fileName, opts, h))),
			hx(string(outputpaths.GetOutputJSFileNameWorker(fileName, opts, h))),
			hx(string(outputpaths.GetOutputDeclarationFileNameWorker(fileName, opts, h))),
			hx(string(outputpaths.GetExternalOutputFileName(fileName, opts, h))),
			hx(outputpaths.GetOutputExtension(fileName.AsString(), opts.Jsx)),
			hx(outputpaths.GetOutputExtensionForFileName(fileName, opts.Jsx)),
			hx(string(outputpaths.ChangeToDeclarationExtension(fileName, h))),
			hx(string(outputpaths.GetSourceFileNameInNewDir(fileName, newDir, common, cs))),
			hx(string(outputpaths.GetSourceMapFilePath(fileName, opts))),
			hx(string(outputpaths.GetBuildInfoFileName(opts, cs))),
			hx(string(paths.JsFilePath())),
			hx(string(paths.SourceMapFilePath())),
			hx(string(paths.DeclarationFilePath())),
			hx(string(paths.DeclarationMapPath())),
			hx(string(paths.ExternalOutputFilePath())),
			hx(encResultRewrites(filtered)),
		}
		fmt.Fprintln(w, strings.Join(out, "\t"))
	}
}
