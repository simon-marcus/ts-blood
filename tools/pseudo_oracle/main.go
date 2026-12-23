// Reads the file records of out/ast.pack, binds each file, calls Go's pseudochecker on the nodes that the Blood
// driver calls it on, and writes one section per file: `@ <file hash>` then one line per result.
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
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/pseudochecker"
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

func expressionKind(k ast.Kind) bool {
	switch k {
	case ast.KindOmittedExpression, ast.KindParenthesizedExpression, ast.KindArrowFunction, ast.KindFunctionExpression,
		ast.KindTypeAssertionExpression, ast.KindAsExpression, ast.KindPrefixUnaryExpression, ast.KindArrayLiteralExpression,
		ast.KindObjectLiteralExpression, ast.KindClassExpression, ast.KindTemplateExpression, ast.KindNumericLiteral,
		ast.KindNoSubstitutionTemplateLiteral, ast.KindStringLiteral, ast.KindBigIntLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword:
		return true
	}
	return false
}

func declarationKind(k ast.Kind) bool {
	switch k {
	case ast.KindParameter, ast.KindVariableDeclaration, ast.KindPropertySignature, ast.KindPropertyDeclaration,
		ast.KindJSDocPropertyTag, ast.KindBindingElement, ast.KindExportAssignment, ast.KindPropertyAccessExpression,
		ast.KindElementAccessExpression, ast.KindBinaryExpression, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment,
		ast.KindCallExpression:
		return true
	}
	return false
}

func signatureKind(k ast.Kind) bool {
	switch k {
	case ast.KindGetAccessor, ast.KindMethodDeclaration, ast.KindFunctionDeclaration, ast.KindConstructor,
		ast.KindMethodSignature, ast.KindCallSignature, ast.KindConstructSignature, ast.KindSetAccessor,
		ast.KindIndexSignature, ast.KindFunctionType, ast.KindConstructorType, ast.KindFunctionExpression,
		ast.KindArrowFunction, ast.KindJSDocSignature:
		return true
	}
	return false
}

func one(file *ast.SourceFile) string {
	binder.BindSourceFile(file)
	pc := pseudochecker.NewPseudoChecker(true, false)
	idx := map[*ast.Node]int{}
	order := make([]*ast.Node, 0, 1024)
	var assign func(n *ast.Node)
	assign = func(n *ast.Node) {
		if n == nil {
			return
		}
		idx[n] = len(order)
		order = append(order, n)
		n.ForEachChild(func(child *ast.Node) bool { assign(child); return false })
	}
	assign(file.AsNode())
	var b strings.Builder
	add := func(kind string, n *ast.Node, t *pseudochecker.PseudoType) {
		fmt.Fprintf(&b, "%d|%s|%s\n", idx[n], kind, pseudochecker.DumpPseudoType(t, idx))
	}
	for _, n := range order {
		k := n.Kind
		if expressionKind(k) {
			add("E", n, pc.GetTypeOfExpression(n))
		} else if k == ast.KindIdentifier && n.Text() == "undefined" {
			add("E", n, pc.GetTypeOfExpression(n))
		}
		if declarationKind(k) && !(k == ast.KindCallExpression && n.Expression().Kind == ast.KindImportKeyword) {
			if k == ast.KindPropertyAccessExpression || k == ast.KindElementAccessExpression || k == ast.KindBinaryExpression {
				// these are expando properties only when they are assignments; typeFromExpandoProperty only reads Type()
				add("D", n, pc.GetTypeOfDeclaration(n))
			} else {
				add("D", n, pc.GetTypeOfDeclaration(n))
			}
		}
		if signatureKind(k) {
			if k == ast.KindGetAccessor || k == ast.KindSetAccessor {
				if n.Symbol() != nil {
					add("R", n, pc.GetReturnTypeOfSignature(n))
					add("A", n, pc.GetTypeOfAccessor(n))
				}
			} else {
				add("R", n, pc.GetReturnTypeOfSignature(n))
			}
		}
	}
	return b.String()
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	must(err)
	_, _, rest := next(data)
	_, index, body := next(rest)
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
	if len(os.Args) > 3 {
		var keep []entry
		filter := os.Args[3]
		for _, e := range entries {
			in := read([]byte(e.record))
			if strings.Contains(in.opts.FileName.AsString(), filter) {
				keep = append(keep, e)
			}
		}
		entries = keep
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
				file := parser.ParseSourceFile(in.opts, in.text, in.kind)
				results[i] = one(file)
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
