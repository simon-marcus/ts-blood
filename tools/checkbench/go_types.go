// Overlay for Go's package checker: see compare.sh.
package checker

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

type emptyProgram struct {
	Program
	options *core.CompilerOptions
}

func (p *emptyProgram) Options() *core.CompilerOptions  { return p.options }
func (p *emptyProgram) SourceFiles() []*ast.SourceFile { return nil }
func (p *emptyProgram) BindSourceFiles()                {}

// DumpTypes prints every type that is a field of a checker over no files: name, id, flags, object flags and more.
func DumpTypes(options *core.CompilerOptions) {
	c, _ := NewChecker(&emptyProgram{options: options}, nil)
	v := reflect.ValueOf(c).Elem()
	last := c.typeofType.id
	for i := range v.NumField() {
		if v.Field(i).Type() != reflect.TypeFor[*Type]() {
			continue
		}
		t := (*Type)(v.Field(i).UnsafePointer())
		if t == nil || t.id > last {
			continue
		}
		fmt.Printf("%s %d %d %d", v.Type().Field(i).Name, t.id, t.flags, t.objectFlags)
		switch {
		case t.flags&TypeFlagsUnionOrIntersection != 0:
			for _, u := range t.Types() {
				fmt.Printf(" %d", u.id)
			}
			if o := t.AsUnionType().origin; o != nil {
				fmt.Printf(" origin %d", o.id)
			}
		case t.flags&TypeFlagsTemplateLiteral != 0:
			x := t.AsTemplateLiteralType()
			fmt.Printf(" %q", strings.Join(x.texts, "|"))
			for _, u := range x.types {
				fmt.Printf(" %d", u.id)
			}
		case t.flags&TypeFlagsLiteral != 0:
			x := t.AsLiteralType()
			fresh := TypeId(0)
			if x.freshType != nil {
				fresh = x.freshType.id
			}
			fmt.Printf(" %v %d %d", x.value, fresh, x.regularType.id)
		case t.flags&TypeFlagsIntrinsic != 0:
			fmt.Printf(" %s", t.AsIntrinsicType().intrinsicName)
		}
		fmt.Println()
	}
}
