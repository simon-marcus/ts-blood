// Overlay for Go's package checker, driven by globals.sh.
package checker

import (
	"fmt"
	"os"
	"strings"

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
	observeSymbols()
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
	if mode == "nodes" || mode == "deep" {
		for i, f := range p.files {
			var visit ast.Visitor
			visit = func(n *ast.Node) bool {
				if ast.IsTypeNode(n) || n.Kind == ast.KindExpressionWithTypeArguments {
					fmt.Printf("%d %d %d %d", i, n.Pos(), n.End(), n.Kind)
					if t := c.getTypeFromTypeNode(n); mode == "deep" {
						dumpDeep(c, t)
					} else {
						dumpCheckbenchType(c, t, true)
					}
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
			fmt.Printf(" %s:%d", memberName(prop.Name()), prop.Flags())
		}
	}
}

// Go assigns process-wide IDs on first use, sometimes in per-checker blocks.
// Blood numbers symbols in file and binder allocation order, then checker order.
// Print internal member names in that coordinate system without changing any
// name, symbol or comparison inside Go. No information is read from Blood.
type symbolOrdinals struct {
	bound  map[*ast.Symbol]uint32
	made   map[*ast.Symbol]uint32
	owners map[string]*ast.Symbol
}

var ordinals *symbolOrdinals

func observeSymbols() {
	if os.Getenv("CHECKBENCH_RAW_SYMBOL_IDS") == "1" {
		return
	}
	ordinals = &symbolOrdinals{make(map[*ast.Symbol]uint32), make(map[*ast.Symbol]uint32), make(map[string]*ast.Symbol)}
	binder.CheckbenchBound = func(s *ast.Symbol) { ordinals.bound[s] = uint32(len(ordinals.bound) + 1) }
	binder.CheckbenchPrivate = observeUniqueName
}

func observeCheckerSymbol(s *ast.Symbol, id uint32) {
	if ordinals != nil {
		ordinals.made[s] = id
	}
}

func observeUniqueName(name string, s *ast.Symbol) {
	if ordinals != nil {
		if prev := ordinals.owners[name]; prev != nil && prev != s {
			panic("two symbols for the same internal name")
		}
		ordinals.owners[name] = s
	}
}

func memberName(name string) string {
	if ordinals == nil {
		return name
	}
	s := ordinals.owners[name]
	if s == nil {
		return name
	}
	id := ordinals.bound[s]
	if id == 0 {
		if ordinals.made[s] == 0 {
			panic("unobserved symbol")
		}
		id = uint32(len(ordinals.bound)) + ordinals.made[s]
	}
	if strings.HasPrefix(name, ast.InternalSymbolNamePrefix+"#") {
		return fmt.Sprintf("%s#%d%s", ast.InternalSymbolNamePrefix, id, name[strings.IndexByte(name, '@'):])
	}
	return fmt.Sprintf("%s%d", name[:strings.LastIndexByte(name, '@')+1], id)
}
