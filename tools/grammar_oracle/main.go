// Reads the file records of out/ast.pack, runs the checker's grammar functions on each and writes one section per file:
// `@ <file hash>` then one line per diagnostic (see zz_grammar.go for the fields).
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func next(data []byte) (name string, value []byte, rest []byte) {
	line, rest, _ := bytes.Cut(data, []byte("\n"))
	parts := strings.Split(string(line), " ")
	n, err := strconv.Atoi(parts[2])
	must(err)
	return parts[1], rest[:n], rest[n+1:]
}

func kindOf(name string) core.ScriptKind {
	switch name {
	case "ScriptKindJS":
		return core.ScriptKindJS
	case "ScriptKindJSX":
		return core.ScriptKindJSX
	case "ScriptKindTSX":
		return core.ScriptKindTSX
	case "ScriptKindJSON":
		return core.ScriptKindJSON
	}
	return core.ScriptKindTS
}

type input struct {
	opts ast.SourceFileParseOptions
	kind core.ScriptKind
	text string
}

func read(data []byte) (in input) {
	for {
		name, value, rest := next(data)
		data = rest
		switch name {
		case "parseOptions":
			must(json.Unmarshal(value, &in.opts))
		case "scriptKind":
			in.kind = kindOf(string(value))
		case "text":
			in.text = string(value)
			return in
		}
	}
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	must(err)
	_, _, rest := next(data)
	_, index, body := next(rest)
	options := checker.GrammarOptions()
	type entry struct{ key, record string }
	var entries []entry
	for line := range strings.Lines(string(index)) {
		parts := strings.Split(strings.TrimSpace(line), "\t")
		if !strings.HasPrefix(parts[0], "file ") {
			continue
		}
		at, _ := strconv.Atoi(parts[1])
		size, _ := strconv.Atoi(parts[2])
		entries = append(entries, entry{parts[0], string(body[at : at+size])})
	}
	results := make([]string, len(entries))
	var wg sync.WaitGroup
	work := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				in := read([]byte(entries[i].record))
				results[i] = checker.GrammarFile(options, in.opts, in.text, in.kind)
			}
		}()
	}
	for i := range entries {
		work <- i
	}
	close(work)
	wg.Wait()
	f, err := os.Create(os.Args[2])
	must(err)
	w := bufio.NewWriter(f)
	for i, e := range entries {
		fmt.Fprintf(w, "@ %s\n", strings.TrimPrefix(e.key, "file "))
		w.WriteString(results[i])
	}
	must(w.Flush())
	must(f.Close())
}
