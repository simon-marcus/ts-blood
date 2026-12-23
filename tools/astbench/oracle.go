// Test-only bridge. Write the Go parser's syntax fields in schema order,
// along with independently computed child order, flags and predicates.
// Numbers are little-endian u32. Zero ends a child run, -1 is a nil list.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

var fields map[string][]string
var w = bufio.NewWriter(os.Stdout)
var r = bufio.NewReader(os.Stdin)

func word(n int) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(n))
	w.Write(b[:])
}

func read() string {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		panic(err)
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		panic(e)
	}
	return string(b)
}

func main() {
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &fields); err != nil {
		panic(err)
	}
	for {
		if _, err := r.Peek(1); err == io.EOF {
			break
		}
		name := tspath.RootedFilePathFromAbsolute(read())
		kind := read()
		text := read()
		opts := ast.SourceFileParseOptions{FileName: name, PathKey: tspath.CaseSensitive.PathKey(name.AsPath())}
		sk := core.EnsureScriptKindFromFileName(name)
		for i := core.ScriptKind(0); i <= core.ScriptKind(7); i++ {
			if i.String() == kind {
				sk = i
				break
			}
		}
		f := parser.ParseSourceFile(opts, text, sk)
		var nodes []*ast.Node
		ids := map[uintptr]int{0: 0}
		var collect func(*ast.Node) bool
		collect = func(n *ast.Node) bool {
			ptr := reflect.ValueOf(n).Pointer()
			if ids[ptr] != 0 {
				return false
			}
			nodes = append(nodes, n)
			ids[ptr] = len(nodes)
			n.ForEachChild(collect)
			return false
		}
		collect(f.AsNode())
		for i := 0; i < len(nodes); i++ {
			for _, doc := range nodes[i].JSDoc(f) {
				collect(doc)
			}
		}
		word(len(nodes))
		ref := func(v reflect.Value) {
			id, ok := ids[v.Pointer()]
			if !ok {
				panic("missing node")
			}
			word(id)
		}
		for _, n := range nodes {
			word(int(n.Kind))
			word(int(n.Flags))
			word(int(n.SubtreeFacts()))
			word(ids[reflect.ValueOf(n.Parent).Pointer()])
			word(int(ast.GetFunctionFlags(n)))
			word(int(ast.GetCombinedNodeFlags(n)))
			word(int(ast.GetCombinedModifierFlags(n)))
			mask := 0
			for bit, flag := range [...]bool{
				ast.IsExpression(n),
				ast.IsTypeNode(n),
				ast.IsDeclaration(n),
				ast.IsStatement(n),
				ast.IsInJSFile(n),
				ast.IsWriteAccess(n),
				ast.IsConstAssertion(n),
				ast.IsLeftHandSideExpression(n),
				ast.IsDeclarationName(n),
				ast.IsPartOfTypeNode(n),
				ast.IsFunctionLike(n),
				ast.IsTypeDeclaration(n),
				ast.IsDeclarationStatement(n),
				ast.IsExpressionNode(n),
				ast.IsTypeOnlyImportOrExportDeclaration(n),
				ast.IsDeclarationNode(n),
				ast.IsLocalsContainer(n),
				ast.IsClassLike(n),
				ast.HasDecorators(n),
				ast.IsAmbientModule(n),
				ast.IsBindingPattern(n),
				ast.IsExternalModuleIndicator(n),
				n.Parent != nil && ast.IsAssignmentTarget(n),
				ast.IsLiteralImportTypeNode(n),
			} {
				if flag {
					mask |= 1 << bit
				}
			}
			word(mask)
			n.ForEachChild(func(x *ast.Node) bool { ref(reflect.ValueOf(x)); return false })
			word(0)
			fs := fields[strings.TrimPrefix(n.Kind.String(), "Kind")]
			if len(fs) == 0 {
				continue
			}
			data := reflect.ValueOf(n).MethodByName("As" + fs[0]).Call(nil)[0].Elem()
			for _, key := range fs[1:] {
				val := data.FieldByName(key)
				if key == "Flags" {
					continue
				}
				if val.Kind() == reflect.Pointer {
					if val.Type().Elem().Name() == "Node" {
						ref(val)
						continue
					}
					if val.IsNil() {
						word(-1)
						continue
					}
					val = val.Elem().FieldByName("Nodes")
				}
				switch val.Kind() {
				case reflect.Slice:
					if val.Type().Elem().Kind() == reflect.String {
						word(0)
						continue
					}
					word(val.Len())
					for i := 0; i < val.Len(); i++ {
						ref(val.Index(i))
					}
				case reflect.String:
					str := val.String()
					word(len(str))
					w.WriteString(str)
				case reflect.Bool:
					if val.Bool() {
						word(1)
					} else {
						word(0)
					}
				case reflect.Int, reflect.Int32, reflect.Int16, reflect.Int8:
					word(int(val.Int()))
				case reflect.Uint, reflect.Uint32, reflect.Uint16, reflect.Uint8:
					word(int(val.Uint()))
				default:
					panic(fmt.Sprintf("%v.%v %v", n.Kind, key, val.Kind()))
				}
			}
		}
	}
	if err := w.Flush(); err != nil {
		panic(err)
	}
}
