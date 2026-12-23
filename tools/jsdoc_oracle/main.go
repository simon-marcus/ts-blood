// Expected results for what JSDoc needs beyond out/ast.pack. Reads the files of that pack and writes one entry for each.
//
// Files that aren't JavaScript: for each node with the flag HasJSDoc, in the order of the walk, a field "lazy" with its
// number and then the tree that parseJSDocForNode gives, even where the parser has parsed the comment already.
//
// JavaScript files: a field "clone" for each of ReparsedClones, and a field "reparsed" for each node within JSDoc, which
// has what GetReparsedNodeForNode gives for it.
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
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func field(b *bytes.Buffer, name string, value string) {
	fmt.Fprintf(b, "@field %s %d\n%s\n", name, len(value), value)
}

func next(data []byte) (name string, value []byte, rest []byte) {
	line, rest, _ := bytes.Cut(data, []byte("\n"))
	parts := strings.Split(string(line), " ")
	n, err := strconv.Atoi(parts[2])
	must(err)
	return parts[1], rest[:n], rest[n+1:]
}

type entry struct {
	key  string
	data []byte
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	must(err)
	_, _, rest := next(data)
	_, index, body := next(rest)
	var entries []entry
	for line := range strings.Lines(string(index)) {
		parts := strings.Split(strings.TrimSpace(line), "\t")
		if !strings.HasPrefix(parts[0], "file ") {
			continue
		}
		at, _ := strconv.Atoi(parts[1])
		size, _ := strconv.Atoi(parts[2])
		entries = append(entries, entry{parts[0], body[at : at+size]})
	}
	results := make([][]byte, len(entries))
	var wg sync.WaitGroup
	work := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range work {
				results[i] = one(entries[i].data)
			}
		})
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
		fmt.Fprintf(w, "@field %s %d\n", strings.Replace(e.key, " ", ":", 1), len(results[i]))
		w.Write(results[i])
		w.WriteByte('\n')
	}
	must(w.Flush())
	must(f.Close())
}

func one(data []byte) []byte {
	var opts ast.SourceFileParseOptions
	var kind core.ScriptKind
	var text string
	for text == "" {
		name, value, rest := next(data)
		data = rest
		switch name {
		case "parseOptions":
			must(json.Unmarshal(value, &opts))
		case "scriptKind":
			for k := core.ScriptKindUnknown; k <= core.ScriptKindJSON; k++ {
				if k.String() == string(value) {
					kind = k
				}
			}
		case "text":
			text = string(value)
			if text == "" {
				return nil
			}
		}
	}
	f := parser.ParseSourceFile(opts, text, kind)
	var out bytes.Buffer
	js := kind == core.ScriptKindJS || kind == core.ScriptKindJSX
	if js {
		for _, n := range f.ReparsedClones {
			field(&out, "clone", describe(n))
		}
	}
	w := walker{f: f, out: &bytes.Buffer{}}
	w.each = func(n *ast.Node, id int) {
		if js {
			if n.Flags&ast.NodeFlagsJSDoc != 0 && n.Flags&ast.NodeFlagsReparsed == 0 {
				field(&out, "reparsed", fmt.Sprintf("%d %s", id, describe(ast.GetReparsedNodeForNode(n))))
			}
		} else if n.Flags&ast.NodeFlagsHasJSDoc != 0 && kind != core.ScriptKindJSON {
			field(&out, "lazy", strconv.Itoa(id))
			inner := walker{f: f, out: &out}
			for _, doc := range parser.ParseJSDocForNode(f, n) {
				inner.visit(doc)
				if doc.Parent != n {
					panic("parent")
				}
			}
		}
	}
	w.visit(f.AsNode())
	return out.Bytes()
}

func kindName(k ast.Kind) string { return strings.TrimPrefix(k.String(), "Kind") }

func describe(n *ast.Node) string {
	return fmt.Sprintf("%s %d %d %d", kindName(n.Kind), n.Pos(), n.End(), n.Flags)
}

// The format of tools/oracle/dump.go, with the parent of each node as well.
type walker struct {
	f     *ast.SourceFile
	out   *bytes.Buffer
	ids   map[*ast.Node]int
	depth int
	each  func(*ast.Node, int)
}

func (w *walker) visit(n *ast.Node) *ast.Node {
	if w.ids == nil {
		w.ids = map[*ast.Node]int{}
	}
	if id := w.ids[n]; id != 0 {
		field(w.out, "reuse", fmt.Sprintf("%d %d", w.depth, id))
		return n
	}
	id := len(w.ids) + 1
	w.ids[n] = id
	text := ""
	if lit := n.LiteralLikeData(); lit != nil {
		text = lit.Text
	} else {
		switch n.Kind {
		case ast.KindIdentifier, ast.KindPrivateIdentifier, ast.KindJSDocText, ast.KindJSDocLink, ast.KindJSDocLinkCode, ast.KindJSDocLinkPlain:
			text = n.Text()
		}
	}
	field(w.out, "node", fmt.Sprintf("%d %d %s %d\n%s", id, w.depth, describe(n), w.ids[n.Parent], text))
	if w.each != nil {
		w.each(n, id)
	}
	w.depth++
	for _, doc := range n.JSDoc(w.f) {
		w.visit(doc)
	}
	list := func(what string, l *ast.NodeList) {
		if l == nil {
			return
		}
		field(w.out, what, fmt.Sprintf("%d %d %d %t %d", w.depth, l.Pos(), l.End(), l.HasTrailingComma(), len(l.Nodes)))
		for _, child := range l.Nodes {
			w.visit(child)
		}
	}
	ast.NewNodeVisitor(w.visit, nil, ast.NodeVisitorHooks{
		VisitNodes: func(l *ast.NodeList, _ *ast.NodeVisitor) *ast.NodeList { list("list", l); return l },
		VisitModifiers: func(m *ast.ModifierList, _ *ast.NodeVisitor) *ast.ModifierList {
			if m != nil {
				list("modifiers", &m.NodeList)
			}
			return m
		},
	}).VisitEachChild(n)
	w.depth--
	return n
}
