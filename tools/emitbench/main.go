// Prints every file of ast.pack with Go's printer and without any transformation.
//
//	go-emit print ast.pack VARIANT OUT   a pack of what was printed, in the order of the index
//	go-emit bench ast.pack FILTER ROUNDS
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/sourcemap"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/parsetestutil"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}

func field(record *[]byte, name string) []byte {
	header, tail, found := bytes.Cut(*record, []byte{'\n'})
	size, ok := strings.CutPrefix(string(header), "@field "+name+" ")
	if !found || !ok {
		panic(name)
	}
	n := number(size)
	*record = tail[n+1:]
	return tail[:n]
}

func put(out *bytes.Buffer, name string, value string) {
	fmt.Fprintf(out, "@field %s %d\n%s\n", name, len(value), value)
}

type job struct {
	key  string
	opts ast.SourceFileParseOptions
	kind core.ScriptKind
	text string
	out  bytes.Buffer
}

func options(variant string) printer.PrinterOptions {
	if strings.HasPrefix(variant, "modules-") {
		return printer.PrinterOptions{NewLine: core.NewLineKindLF}
	}
	switch variant {
	case "plain", "synthetic", "cloned", "erased", "stress":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF}
	case "no-comments":
		return printer.PrinterOptions{NewLine: core.NewLineKindCRLF, RemoveComments: true, InlineSources: true, OmitBraceSourceMapPositions: true}
	case "newlines":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, PreserveSourceNewlines: true, NeverAsciiEscape: true, OmitTrailingSemicolon: true, Target: core.ScriptTargetES2021}
	case "jsdoc-style":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, OnlyPrintJSDocStyle: true, TerminateUnterminatedLiterals: true}
	case "single-line":
		return printer.PrinterOptions{RemoveComments: true, OmitTrailingSemicolon: true, NeverAsciiEscape: true}
	}
	panic("unknown variant")
}

func (j *job) print(variant string) {
	defer func() {
		if e := recover(); e != nil {
			j.out.Reset()
			put(&j.out, "panic", fmt.Sprint(e))
		}
	}()
	file := parser.ParseSourceFile(j.opts, j.text, j.kind)
	ec := printer.NewEmitContext()
	if strings.HasPrefix(variant, "modules-") {
		file = moduleFile(ec, file, variant)
	}
	switch variant {
	case "cloned":
		var v *ast.NodeVisitor
		v = ec.NewNodeVisitor(func(n *ast.Node) *ast.Node {
			updated := v.VisitEachChild(n)
			if updated == n {
				updated = n.Clone(ec.Factory)
			}
			return updated
		})
		file = v.VisitSourceFile(file)
	case "erased":
		file = tstransforms.NewTypeEraserTransformer(&transformers.TransformOptions{CompilerOptions: &core.CompilerOptions{}, Context: ec}).TransformSourceFile(file)
	case "stress":
		file = stressFile(ec, file)
	}
	p := printer.NewPrinter(options(variant), printer.PrintHandlers{}, ec)
	switch variant {
	case "synthetic":
		parsetestutil.MarkSyntheticRecursive(file.AsNode())
		put(&j.out, "text", p.EmitSourceFile(file))
	case "single-line":
		var lines strings.Builder
		for _, n := range file.Statements.Nodes {
			w, done := printer.GetSingleLineStringWriter()
			p.Write(n, file, w, nil)
			lines.WriteString(w.String())
			lines.WriteString("\n")
			done()
		}
		put(&j.out, "text", lines.String())
	default:
		w := printer.NewTextWriter(p.Options.NewLine.GetNewLineCharacter(), 0)
		g := sourcemap.NewGenerator("out.js", "", "/", tspath.CaseSensitive)
		p.Write(file.AsNode(), file, w, g)
		put(&j.out, "text", w.String())
		put(&j.out, "map", g.String())
	}
}

func main() {
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	field(&data, "stage")
	index := string(field(&data, "index"))
	kinds := map[string]core.ScriptKind{}
	for _, k := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX, core.ScriptKindJSON} {
		kinds[k.String()] = k
	}
	var jobs []*job
	for line := range strings.SplitSeq(index, "\n") {
		if !strings.HasPrefix(line, "file ") {
			continue
		}
		parts := strings.Split(line, "\t")
		off := number(parts[1])
		record := data[off : off+number(parts[2])]
		j := &job{key: parts[0]}
		field(&record, "path")
		if err := json.Unmarshal(field(&record, "parseOptions"), &j.opts); err != nil {
			panic(err)
		}
		kind, ok := kinds[string(field(&record, "scriptKind"))]
		if !ok {
			panic("unknown script kind")
		}
		j.kind = kind
		j.text = string(field(&record, "text"))
		jobs = append(jobs, j)
	}
	if os.Args[1] == "bench" {
		bench(jobs, os.Args[3], number(os.Args[4]))
		return
	}
	var wg sync.WaitGroup
	next := make(chan *job)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for j := range next {
				j.print(os.Args[3])
			}
		})
	}
	for _, j := range jobs {
		next <- j
	}
	close(next)
	wg.Wait()
	f, err := os.Create(os.Args[4])
	if err != nil {
		panic(err)
	}
	var table, body bytes.Buffer
	for _, j := range jobs {
		fmt.Fprintf(&table, "%s\t%d\t%d\n", j.key, body.Len(), j.out.Len())
		body.Write(j.out.Bytes())
	}
	var head bytes.Buffer
	put(&head, "stage", "emit")
	put(&head, "index", table.String())
	f.Write(head.Bytes())
	f.Write(body.Bytes())
	if err := f.Close(); err != nil {
		panic(err)
	}
}

// Time of the printer only, on files parsed before. Files with a panic are left out, as in Blood.
func bench(jobs []*job, filter string, rounds int) {
	runtime.GOMAXPROCS(1)
	debug.SetGCPercent(100)
	var files []*ast.SourceFile
	size := 0
	for _, j := range jobs {
		if !strings.Contains(string(j.opts.FileName), filter) {
			continue
		}
		j.print("plain")
		if bytes.HasPrefix(j.out.Bytes(), []byte("@field panic")) {
			continue
		}
		size += len(j.text)
		files = append(files, parser.ParseSourceFile(j.opts, j.text, j.kind))
	}
	for _, maps := range []bool{false, true} {
		for range rounds {
			runtime.GC()
			start := time.Now()
			written := 0
			w := printer.NewTextWriter("\n", 0)
			p := printer.NewPrinter(options("plain"), printer.PrintHandlers{}, nil)
			for _, f := range files {
				var g *sourcemap.Generator
				if maps {
					g = sourcemap.NewGenerator("out.js", "", "/", tspath.CaseSensitive)
				}
				p.Write(f.AsNode(), f, w, g)
				written += len(w.String())
				if maps {
					written += len(g.String())
				}
			}
			dt := time.Since(start)
			fmt.Printf("files=%d maps=%v in=%d out=%d ns=%d MB/s=%.1f\n", len(files), maps, size, written, dt.Nanoseconds(), float64(size)/dt.Seconds()/1e6)
		}
	}
}
