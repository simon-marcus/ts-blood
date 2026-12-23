// Overlay for Go's package checker, driven by globals.sh.
package checker

import (
	"fmt"
	"os"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type libraryProgram struct {
	emptyProgram
	files []*ast.SourceFile
}

func (p *libraryProgram) SourceFiles() []*ast.SourceFile { return p.files }
func (p *libraryProgram) BindSourceFiles() {
	for _, f := range p.files {
		binder.BindSourceFile(f)
	}
}

func DumpGlobals(mode string, paths []string) {
	p := &libraryProgram{emptyProgram: emptyProgram{options: &core.CompilerOptions{}}}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		opts := ast.SourceFileParseOptions{FileName: tspath.RootedFilePath(path), PathKey: tspath.CaseSensitive.PathKey(tspath.RootedPath(path))}
		file := parser.ParseSourceFile(opts, string(data), core.ScriptKindTS)
		if len(file.Diagnostics()) != 0 {
			panic(path)
		}
		p.files = append(p.files, file)
	}
	c, _ := NewChecker(p, nil)
	if mode == "nodes" {
		for i, f := range p.files {
			var visit ast.Visitor
			visit = func(n *ast.Node) bool {
				if ast.IsTypeNode(n) || n.Kind == ast.KindExpressionWithTypeArguments {
					fmt.Printf("%d %d %d %d", i, n.Pos(), n.End(), n.Kind)
					dumpCheckbenchType(c, c.getTypeFromTypeNode(n), true)
					fmt.Println()
				}
				return n.ForEachChild(visit)
			}
			f.ForEachChild(visit)
		}
		return
	}
	for name, s := range c.globals.All() {
		fmt.Printf("%s %d %d", name, s.Flags(), len(s.Declarations()))
		if mode != "scope" {
			dumpCheckbenchType(c, c.getDeclaredTypeOfSymbol(s), mode == "members")
		}
		fmt.Println()
	}
}

func dumpCheckbenchType(c *Checker, t *Type, members bool) {
	fmt.Printf(" %d %d %d", t.id, t.flags, t.objectFlags)
	if members {
		for _, prop := range c.getPropertiesOfType(t) {
			fmt.Printf(" %s:%d", prop.Name(), prop.Flags())
		}
	}
}
