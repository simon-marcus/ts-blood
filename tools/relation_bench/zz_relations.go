// Overlay for Go's package checker: the lines of main.blood. Run by compare.py.
package checker

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type relationProgram struct {
	Program
	options *core.CompilerOptions
	files   []*ast.SourceFile
}

func (p *relationProgram) Options() *core.CompilerOptions  { return p.options }
func (p *relationProgram) SourceFiles() []*ast.SourceFile { return p.files }
func (p *relationProgram) BindSourceFiles() {
	for _, f := range p.files {
		binder.BindSourceFile(f)
	}
}

const relationTypes = 24
const relationFailures = 60

func relationFile(path string) *ast.SourceFile {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	opts := ast.SourceFileParseOptions{FileName: tspath.RootedFilePath(path), PathKey: tspath.CaseSensitive.PathKey(tspath.RootedPath(path))}
	return parser.ParseSourceFile(opts, string(data), core.ScriptKindTS)
}

func DumpRelations(lib string, paths []string, errors bool) {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for i, path := range paths {
		fmt.Fprintf(w, "@ %d %s\n", i, path)
		file := relationFile(path)
		if len(file.Diagnostics()) != 0 {
			continue
		}
		dumpRelations(w, []*ast.SourceFile{relationFile(lib), file}, errors)
		w.Flush()
	}
}

func dumpRelations(w *bufio.Writer, files []*ast.SourceFile, errors bool) {
	// Go's checker may panic over this small a host: the comparison leaves such files out.
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(w, "panic %v\n", r)
		}
	}()
	c, _ := NewChecker(&relationProgram{options: &core.CompilerOptions{}, files: files}, nil)
	var pool []*Type
	var visit ast.Visitor
	visit = func(n *ast.Node) bool {
		if len(pool) >= relationTypes {
			return false
		}
		if ast.IsTypeNode(n) {
			if t := c.getTypeFromTypeNode(n); !slices.Contains(pool, t) {
				pool = append(pool, t)
			}
		}
		n.ForEachChild(visit)
		return false
	}
	files[1].ForEachChild(visit)
	relations := []*Relation{c.subtypeRelation, c.strictSubtypeRelation, c.assignableRelation, c.comparableRelation, c.identityRelation}
	state := func(name string) {
		fmt.Fprintf(w, "%s %d %d %d", name, c.TypeCount, c.SymbolCount, c.SignatureCount)
		for _, r := range relations {
			fmt.Fprintf(w, " %d", r.size())
		}
		fmt.Fprintln(w)
	}
	state("collected")
	for _, s := range pool {
		fmt.Fprintf(w, "%d %d %d\n", s.id, s.flags, s.objectFlags)
	}
	var failed [][2]*Type
	for _, s := range pool {
		fmt.Fprintf(w, "%d:", s.id)
		for _, t := range pool {
			bits := 0
			for i, r := range relations {
				if c.isTypeRelatedTo(s, t, r) {
					bits |= 1 << i
				} else if i == 2 {
					failed = append(failed, [2]*Type{s, t})
				}
			}
			fmt.Fprintf(w, " %d", bits)
		}
		fmt.Fprintln(w)
	}
	state("related")
	if !errors {
		return
	}
	for i, pair := range failed {
		if i == relationFailures {
			break
		}
		fmt.Fprintf(w, "error %d %d\n", pair[0].id, pair[1].id)
		var diags []*ast.Diagnostic
		c.checkTypeRelatedToEx(pair[0], pair[1], c.assignableRelation, files[1].AsNode(), nil, &diags)
		for _, d := range diags {
			putRelationDiagnostic(w, d, 1)
		}
	}
	state("reported")
}

func putRelationDiagnostic(w *bufio.Writer, d *ast.Diagnostic, depth int) {
	fmt.Fprintf(w, "%s%d %d %d", strings.Repeat(" ", depth), d.Code(), d.Pos(), d.End())
	for _, a := range d.MessageArgs() {
		fmt.Fprintf(w, " | %s", strings.ReplaceAll(a, "\n", " "))
	}
	fmt.Fprintln(w)
	for _, m := range d.MessageChain() {
		putRelationDiagnostic(w, m, depth+1)
	}
	for _, m := range d.RelatedInformation() {
		fmt.Fprint(w, "related ")
		putRelationDiagnostic(w, m, depth+1)
	}
}
