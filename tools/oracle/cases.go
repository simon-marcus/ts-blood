package testrunner

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/repo"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/baseline"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/harnessutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

var stage string

func Oracle() {
	args := os.Args[1:]
	if len(args) >= 2 {
		stage = args[0]
		switch stage {
		case "cases":
			if len(args) == 2 {
				runPack(args[1])
				return
			}
		case "ast", "bind", "scan":
			if args[1] != "--cases" {
				dumpFiles(args[1:])
				return
			}
			if stage != "scan" && len(args) == 3 {
				runPack(args[2])
				return
			}
		}
	}
	fmt.Fprintln(os.Stderr, "usage: oracle cases OUT | (ast|bind) --cases OUT | (scan|ast|bind) FILE...")
	os.Exit(2)
}

func runPack(path string) {
	core.ApplyDebugStackLimit()
	must(os.Setenv("TS_TEST_PROGRAM_SINGLE_THREADED", "true"))
	must(os.Unsetenv("TS_CHECK_ORDER_FUZZ"))
	harnessutil.OracleProgramOnly = stage != "cases"
	baseline.Run = capture
	os.Args = os.Args[:1]
	testing.Main(regexp.MatchString, []testing.InternalTest{{Name: "Oracle", F: func(t *testing.T) {
		t.Run("suites", func(t *testing.T) {
			for _, suite := range []CompilerTestType{TestTypeRegression, TestTypeConformance} {
				NewCompilerBaselineRunner(suite).RunTests(t)
			}
		})
		if t.Failed() {
			return
		}
		if stage == "cases" {
			addLibraries()
			compareReferences()
			pending.Range(func(key, _ any) bool { t.Fatalf("uncaptured baseline for %v", key); return false })
		}
		output.write(path)
	}}}, nil, nil)
}

var pending, checked sync.Map
var reference = filepath.Join(repo.TestDataPath(), "baselines", "reference")
var kinds = map[string]string{
	".errors.txt": "errors", ".types": "types", ".symbols": "symbols", ".js": "js",
	".js.map": "map", ".sourcemap.txt": "sourcemap", ".trace.json": "trace", ".contentmapper": "contentmapper",
}

func difference(path, why string) {
	output.count("differences")
	fmt.Fprintf(os.Stderr, "%s: %s\n", path, why)
}

// All baseline subtests are synchronous children of one configured test.
func capture(t *testing.T, name, actual string, opts baseline.Options) {
	path := filepath.Join(opts.Subfolder, name)
	checked.Store(path, true)
	expected, err := os.ReadFile(filepath.Join(reference, path))
	if err != nil && !os.IsNotExist(err) {
		panic(err)
	}
	parent := t.Name()[:strings.LastIndexByte(t.Name(), '/')]
	b, _ := pending.LoadOrStore(parent, &record{})
	var kind string
	for suffix, field := range kinds {
		if strings.HasSuffix(name, suffix) {
			kind = field
			break
		}
	}
	if kind == "" {
		panic("unknown baseline " + name)
	}
	if actual == baseline.NoContent {
		b.(*record).field("absent", kind)
		if err == nil {
			difference(path, "expected absence")
		}
		return
	}
	if err != nil {
		difference(path, "missing reference")
	} else if !bytes.Equal(expected, []byte(actual)) {
		difference(path, "content mismatch")
	}
	b.(*record).field(kind, actual)
	output.count(kind)
}

func compareReferences() {
	for _, suite := range []string{"compiler", "conformance"} {
		files, err := os.ReadDir(filepath.Join(reference, suite))
		must(err)
		for _, f := range files {
			path := filepath.Join(suite, f.Name())
			if _, ok := checked.Load(path); !ok {
				output.count("unvisited")
				fmt.Fprintf(os.Stderr, "%s: not visited by runner\n", path)
			}
		}
	}
	fmt.Fprintf(os.Stderr, "reference differences: %d generated, %d unvisited\n", output.counts["differences"], output.counts["unvisited"])
}

var blobs sync.Map

func addFile(r *record, kind, path, content string) {
	var b record
	b.field("path", path)
	b.field("text", content)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(b.String())))
	if _, loaded := blobs.LoadOrStore(hash, true); !loaded {
		output.add("file "+hash, b.String())
		output.count("files")
	}
	r.field(kind, hash)
}

func addLibraries() {
	var r record
	lib := bundled.WrapFS(nil)
	for _, name := range bundled.LibNames {
		path := bundled.LibPath().ResolveFile(name)
		text, ok := lib.ReadFile(path)
		if !ok {
			panic(name)
		}
		addFile(&r, "file", path.AsString(), text)
	}
	output.add("shared libs", r.String())
}

func exportCase(t *testing.T, suite string, c *compilerTest, payload *testCaseContent) {
	var r record
	r.field("name", c.configuredName)
	r.field("suite", suite)
	if stage == "cases" {
		cfg := c.result.Program.Program().CommandLine()
		r.field("cwd", c.currentDirectory.AsString())
		r.field("base", cfg.BaseDirectory().AsString())
		r.field("caseSensitive", strconv.FormatBool(cfg.CaseSensitivity() == tspath.CaseSensitive))
		r.json("roots", cfg.FileNames())
		r.json("options", c.options)
		r.json("compilerOptions", tsoptions.ConvertToTSConfig(cfg, "").CompilerOptions)
		r.json("harness", c.harnessOptions)
		rel, err := filepath.Rel(repo.TestDataPath(), c.filename)
		must(err)
		original, err := os.ReadFile(c.filename)
		must(err)
		addFile(&r, "original", filepath.ToSlash(rel), string(original))
		for _, f := range c.tsConfigFiles {
			addFile(&r, "config", f.UnitName, f.Content)
		}
		namesOf := func(group []*harnessutil.TestFile) []string {
			names := make([]string, 0, len(group))
			for _, f := range group {
				names = append(names, f.UnitName)
			}
			return names
		}
		r.json("inputs", namesOf(c.toBeCompiled))
		r.json("others", namesOf(c.otherFiles))
		links := map[string]string{}
		for _, path := range slices.Sorted(maps.Keys(c.result.OracleFiles)) {
			f := c.result.OracleFiles[path].(*fstest.MapFile)
			if f.Mode&fs.ModeSymlink != 0 {
				links[path] = string(f.Data)
			} else {
				addFile(&r, "file", path, string(f.Data))
			}
		}
		r.json("symlinks", links)
		if b, ok := pending.LoadAndDelete(t.Name()); ok {
			r.WriteString(b.(*record).String())
		} else {
			panic("missing baseline callbacks for " + t.Name())
		}
	} else {
		dumpCase(&r, c, payload)
	}
	output.add("case "+suite+"/"+c.configuredName, r.String())
	output.count(suite)
}
