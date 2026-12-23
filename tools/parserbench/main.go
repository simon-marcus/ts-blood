// Build inside the pinned compiler module with an overlay. No changes to the reference checkout.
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
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type source struct {
	opts ast.SourceFileParseOptions
	text string
	kind core.ScriptKind
}

func number(b []byte) int {
	n, err := strconv.Atoi(string(b))
	if err != nil {
		panic(err)
	}
	return n
}
func field(b *[]byte, name string) []byte {
	head, tail, ok := bytes.Cut(*b, []byte("\n"))
	prefix := "@field " + name + " "
	if !ok || !bytes.HasPrefix(head, []byte(prefix)) {
		panic("expected " + name)
	}
	n := number(head[len(prefix):])
	if tail[n] != '\n' {
		panic("bad length")
	}
	*b = tail[n+1:]
	return tail[:n]
}
func load(path, filter string) []source {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	field(&data, "stage")
	index := field(&data, "index")
	var files []source
	for line := range bytes.SplitSeq(index, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("file ")) {
			continue
		}
		parts := bytes.Split(line, []byte("\t"))
		at, size := number(parts[1]), number(parts[2])
		b := data[at : at+size]
		if !strings.Contains(string(field(&b, "path")), filter) {
			continue
		}
		var opt struct {
			FileName, PathKey              string
			ExternalModuleIndicatorOptions ast.ExternalModuleIndicatorOptions
		}
		if err := json.Unmarshal(field(&b, "parseOptions"), &opt); err != nil {
			panic(err)
		}
		k := map[string]core.ScriptKind{"ScriptKindTS": core.ScriptKindTS, "ScriptKindJS": core.ScriptKindJS, "ScriptKindTSX": core.ScriptKindTSX, "ScriptKindJSX": core.ScriptKindJSX, "ScriptKindJSON": core.ScriptKindJSON}[string(field(&b, "scriptKind"))]
		files = append(files, source{ast.SourceFileParseOptions{FileName: tspath.RootedFilePathFromNormalized(opt.FileName), PathKey: tspath.PathKeyFromCanonical(opt.PathKey), ExternalModuleIndicatorOptions: opt.ExternalModuleIndicatorOptions}, string(field(&b, "text")), k})
	}
	return files
}
func main() {
	files := load(os.Args[2], os.Args[3])
	if os.Args[1] == "counts" {
		for _, f := range files {
			sf := parser.ParseSourceFile(f.opts, f.text, f.kind)
			fmt.Println(sf.NodeCount, sf.TextCount, sf.IdentifierCount)
		}
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if os.Args[1] == "bench1" {
		workers = 1
		runtime.GOMAXPROCS(1)
	}
	counts := make([]int, len(files))
	var size int
	for _, f := range files {
		size += len(f.text)
	}
	if workers > 1 { // the largest file first, as in the harness
		slices.SortStableFunc(files, func(a, b source) int { return len(b.text) - len(a.text) })
	}
	parse := func(i int) { f := &files[i]; counts[i] = parser.ParseSourceFile(f.opts, f.text, f.kind).NodeCount }
	const repeats = 10
	start := time.Now()
	for range repeats {
		if workers == 1 {
			for i := range files {
				parse(i)
			}
			continue
		}
		jobs := make(chan int, len(files))
		for i := range files {
			jobs <- i
		}
		close(jobs)
		var group sync.WaitGroup
		for range min(workers, len(files)) {
			group.Go(func() {
				for i := range jobs {
					parse(i)
				}
			})
		}
		group.Wait()
	}
	elapsed := time.Since(start)
	var nodes int
	for _, n := range counts {
		nodes += n
	}
	fmt.Printf("files=%d passes=%d bytes=%d nodes=%d ns=%d MB/s=%.2f nodes/s=%.0f\n", len(files), repeats, size*repeats, nodes*repeats, elapsed.Nanoseconds(), float64(size*repeats)/1e6/elapsed.Seconds(), float64(nodes*repeats)/elapsed.Seconds())
}
