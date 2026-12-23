// Added to tsctests only by pack.py's overlay.
package tsctests

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type entry struct {
	kind  string
	data  string
	mtime time.Time
}

func snapshot(s *TestSys) map[string]entry {
	result := map[string]entry{}
	for path, f := range s.mapFs().Entries() {
		switch {
		case f.Mode&fs.ModeSymlink != 0:
			result[path] = entry{"link", string(f.Data), f.ModTime}
		case f.Mode.IsRegular():
			kind := "file"
			if s.fs.defaultLibs != nil && s.fs.defaultLibs.Has(tspath.RootedPathFromNormalized(path)) {
				kind = "lib"
			}
			result[path] = entry{kind, string(f.Data), f.ModTime}
		}
	}
	for path, e := range result {
		if e.kind == "link" {
			e.data, _ = s.mapFs().GetTargetOfSymlink(path)
			result[path] = e
		}
	}
	return result
}

type record struct{ bytes.Buffer }

func (r *record) number(n int) {
	if err := binary.Write(&r.Buffer, binary.LittleEndian, uint32(n)); err != nil {
		panic(err)
	}
}
func (r *record) text(s string) { r.number(len(s)); r.WriteString(s) }
func (r *record) step(caption string, args []string, before, after map[string]entry, expectedDiff string) {
	r.text(caption)
	r.text(expectedDiff)
	r.number(len(args))
	for _, a := range args {
		r.text(a)
	}
	var paths []string
	for p, e := range after {
		if before[p] != e {
			paths = append(paths, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	slices.SortStableFunc(paths, func(a, b string) int { return after[a].mtime.Compare(after[b].mtime) })
	r.number(len(paths))
	for _, p := range paths {
		r.text(p)
		r.text(after[p].kind)
		if after[p].kind != "lib" {
			r.text(after[p].data)
		}
	}
}
func capture(test *tscInput, s *TestSys) *record {
	r := new(record)
	r.text(s.cwd.AsString())
	r.text(s.defaultLibraryPath.AsString())
	r.text(tscDefaultLibContent)
	if test.ignoreCase {
		r.number(0)
	} else {
		r.number(1)
	}
	if s.outputIsTTY {
		r.number(1)
	} else {
		r.number(0)
	}
	r.number(s.GetWidthOfTerminal())
	r.number(len(s.env))
	for _, k := range slices.Sorted(maps.Keys(s.env)) {
		r.text(k)
		r.text(s.env[k])
	}
	r.number(1 + len(test.edits))
	r.step("", test.commandLineArgs, nil, snapshot(s), "")
	return r
}
func (r *record) save(t *testing.T, test *tscInput, scenario string) {
	path := filepath.Join(os.Getenv("SCENARIOS"), test.getBaselineSubFolder(), scenario, strings.ReplaceAll(test.subScenario, " ", "-")+".js")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, r.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
