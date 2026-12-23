// Time the binder only, with the same pre-parsed files and order as harness bind-bench.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if stage := string(field(&data, "stage")); stage != "bind" && stage != "ast" {
		panic("expected bind or ast pack")
	}
	filter := ""
	if len(os.Args) > 2 {
		filter = os.Args[2]
	}
	index := string(field(&data, "index"))
	kinds := map[string]core.ScriptKind{}
	for _, k := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX, core.ScriptKindJSON} {
		kinds[k.String()] = k
	}
	type input struct {
		opts ast.SourceFileParseOptions
		text string
		kind core.ScriptKind
	}
	var inputs []input
	for line := range strings.SplitSeq(index, "\n") {
		if !strings.HasPrefix(line, "file ") {
			continue
		}
		parts := strings.Split(line, "\t")
		off := number(parts[1])
		record := data[off : off+number(parts[2])]
		path := string(field(&record, "path"))
		if !strings.Contains(path, filter) && !strings.Contains(parts[0], filter) {
			continue
		}
		var in input
		if err := json.Unmarshal(field(&record, "parseOptions"), &in.opts); err != nil {
			panic(err)
		}
		kind, ok := kinds[string(field(&record, "scriptKind"))]
		if !ok {
			panic("unknown script kind")
		}
		in.kind = kind
		in.text = string(field(&record, "text"))
		inputs = append(inputs, in)
	}
	if runtime.GOMAXPROCS(0) > 1 && len(inputs) < 256 { // the largest file first, as in the harness
		slices.SortStableFunc(inputs, func(a, b input) int { return len(b.text) - len(a.text) })
	}
	const passes = 10
	files := make([]*ast.SourceFile, len(inputs))
	nodes, symbols := 0, 0
	var dt time.Duration
	for range passes {
		for i, in := range inputs {
			files[i] = parser.ParseSourceFile(in.opts, in.text, in.kind)
		}
		runtime.GC()
		runtime.GC()
		start := time.Now()
		// GOMAXPROCS says how many threads bind.
		var next atomic.Int64
		var wg sync.WaitGroup
		for range runtime.GOMAXPROCS(0) {
			wg.Go(func() {
				for i := next.Add(1) - 1; i < int64(len(files)); i = next.Add(1) - 1 {
					binder.BindSourceFile(files[i])
				}
			})
		}
		wg.Wait()
		dt += time.Since(start)
		for _, f := range files {
			nodes += int(f.NodeCount)
			symbols += int(f.SymbolCount)
		}
	}
	fmt.Printf("files=%d passes=%d nodes=%d symbols=%d ns=%d nodes/s=%d\n", len(files), passes, nodes, symbols, dt.Nanoseconds(), int(float64(nodes)/dt.Seconds()))
}
