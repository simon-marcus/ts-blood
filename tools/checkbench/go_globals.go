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
	for name, s := range c.globals.All() {
		fmt.Printf("%s %d %d", name, s.Flags(), len(s.Declarations()))
		if mode != "scope" {
			t := c.getDeclaredTypeOfSymbol(s)
			fmt.Printf(" %d %d %d", t.id, t.flags, t.objectFlags)
			if mode == "members" {
				for _, prop := range c.getPropertiesOfType(t) {
					fmt.Printf(" %s:%d", prop.Name(), prop.Flags())
				}
			}
		}
		fmt.Println()
	}
}
