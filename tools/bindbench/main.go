// Time the binder only, with the same pre-parsed files and order as harness bind-bench.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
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
	if tail[n] != '\n' {
		panic("field terminator")
	}
	*record = tail[n+1:]
	return tail[:n]
}

func main() {
	runtime.GOMAXPROCS(1)
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if string(field(&data, "stage")) != "bind" {
		panic("expected bind pack")
	}
	index := string(field(&data, "index"))
	kinds := map[string]core.ScriptKind{}
	for _, k := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX, core.ScriptKindJSON} {
		kinds[k.String()] = k
	}
	var files []*ast.SourceFile
	var nodes int
	for line := range strings.SplitSeq(index, "\n") {
		if !strings.HasPrefix(line, "file ") {
			continue
		}
		parts := strings.Split(line, "\t")
		off := number(parts[1])
		record := data[off : off+number(parts[2])]
		field(&record, "path")
		var opts ast.SourceFileParseOptions
		if err := json.Unmarshal(field(&record, "parseOptions"), &opts); err != nil {
			panic(err)
		}
		kind, ok := kinds[string(field(&record, "scriptKind"))]
		if !ok {
			panic("unknown script kind")
		}
		f := parser.ParseSourceFile(opts, string(field(&record, "text")), kind)
		nodes += int(f.NodeCount)
		files = append(files, f)
	}
	runtime.GC()
	runtime.GC()
	start := time.Now()
	for _, f := range files {
		binder.BindSourceFile(f)
	}
	dt := time.Since(start)
	symbols := 0
	for _, f := range files {
		symbols += int(f.SymbolCount)
	}
	fmt.Printf("files=%d nodes=%d symbols=%d ns=%d nodes/s=%d\n", len(files), nodes, symbols, dt.Nanoseconds(), int(float64(nodes)/dt.Seconds()))
}
