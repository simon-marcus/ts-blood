// Overlay for Go's package pseudochecker: see run.sh.
package pseudochecker

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

func DumpPseudoType(t *PseudoType, idx map[*ast.Node]int) string {
	if t == nil {
		return "nil"
	}
	ni := func(n *ast.Node) int {
		if n == nil {
			return 0
		}
		if v, ok := idx[n]; ok {
			return v
		}
		return -1
	}
	nt := func(t *PseudoType) string { return DumpPseudoType(t, idx) }
	params := func(ps []*PseudoParameter) string {
		parts := make([]string, 0, len(ps))
		for _, p := range ps {
			if p == nil {
				parts = append(parts, "nil")
				continue
			}
			parts = append(parts, fmt.Sprintf("r%d,n%d,o%d,%s", b2i(p.Rest), ni(p.Name), b2i(p.Optional), nt(p.Type)))
		}
		return strings.Join(parts, ";")
	}
	nodes := func(ns []*ast.Node) string {
		parts := make([]string, 0, len(ns))
		for _, n := range ns {
			parts = append(parts, fmt.Sprintf("%d", ni(n)))
		}
		return strings.Join(parts, ";")
	}
	tps := func(ts []*ast.TypeParameterDeclaration) string {
		parts := make([]string, 0, len(ts))
		for _, n := range ts {
			parts = append(parts, fmt.Sprintf("%d", ni(n.AsNode())))
		}
		return strings.Join(parts, ";")
	}
	switch t.Kind {
	case PseudoTypeKindDirect:
		return fmt.Sprintf("D(%d)", ni(t.AsPseudoTypeDirect().TypeNode))
	case PseudoTypeKindInferred:
		d := t.AsPseudoTypeInferred()
		return fmt.Sprintf("I(%d,%d,[%s])", ni(d.Expression), b2i(d.IsSignatureReturn), nodes(d.ErrorNodes))
	case PseudoTypeKindNoResult:
		return fmt.Sprintf("N(%d)", ni(t.AsPseudoTypeNoResult().Declaration))
	case PseudoTypeKindMaybeConstLocation:
		d := t.AsPseudoTypeMaybeConstLocation()
		return fmt.Sprintf("M(%d,%s,%s)", ni(d.Node), nt(d.ConstType), nt(d.RegularType))
	case PseudoTypeKindUnion:
		parts := make([]string, 0, len(t.AsPseudoTypeUnion().Types))
		for _, x := range t.AsPseudoTypeUnion().Types {
			parts = append(parts, nt(x))
		}
		return fmt.Sprintf("U(%s)", strings.Join(parts, ","))
	case PseudoTypeKindUndefined:
		return "Undef"
	case PseudoTypeKindNull:
		return "Null"
	case PseudoTypeKindAny:
		return "Any"
	case PseudoTypeKindString:
		return "Str"
	case PseudoTypeKindNumber:
		return "Num"
	case PseudoTypeKindBigInt:
		return "BigInt"
	case PseudoTypeKindBoolean:
		return "Bool"
	case PseudoTypeKindFalse:
		return "False"
	case PseudoTypeKindTrue:
		return "True"
	case PseudoTypeKindSingleCallSignature:
		d := t.AsPseudoTypeSingleCallSignature()
		return fmt.Sprintf("S(%d,[%s],[%s],%s)", ni(d.Signature), tps(d.TypeParameters), params(d.Parameters), nt(d.ReturnType))
	case PseudoTypeKindTuple:
		parts := make([]string, 0, len(t.AsPseudoTypeTuple().Elements))
		for _, x := range t.AsPseudoTypeTuple().Elements {
			parts = append(parts, nt(x))
		}
		return fmt.Sprintf("T(%s)", strings.Join(parts, ","))
	case PseudoTypeKindObjectLiteral:
		parts := make([]string, 0, len(t.AsPseudoTypeObjectLiteral().Elements))
		for _, e := range t.AsPseudoTypeObjectLiteral().Elements {
			parts = append(parts, dumpElement(e, ni, nt, params, tps))
		}
		return fmt.Sprintf("O(%s)", strings.Join(parts, ";"))
	case PseudoTypeKindStringLiteral:
		return fmt.Sprintf("SL(%d)", ni(t.AsPseudoTypeLiteral().Node))
	case PseudoTypeKindNumericLiteral:
		return fmt.Sprintf("NL(%d)", ni(t.AsPseudoTypeLiteral().Node))
	case PseudoTypeKindBigIntLiteral:
		return fmt.Sprintf("BL(%d)", ni(t.AsPseudoTypeLiteral().Node))
	}
	return "?"
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func dumpElement(e *PseudoObjectElement, ni func(*ast.Node) int, nt func(*PseudoType) string, params func([]*PseudoParameter) string, tps func([]*ast.TypeParameterDeclaration) string) string {
	if e == nil {
		return "nil"
	}
	switch e.Kind {
	case PseudoObjectElementKindMethod:
		d := e.AsPseudoObjectMethod()
		return fmt.Sprintf("M(n%d,o%d,s%d,[%s],[%s],%s)", ni(e.Name), b2i(e.Optional), ni(d.Signature), tps(d.TypeParameters), params(d.Parameters), nt(d.ReturnType))
	case PseudoObjectElementKindPropertyAssignment:
		d := e.AsPseudoPropertyAssignment()
		return fmt.Sprintf("P(n%d,o%d,r%d,%s)", ni(e.Name), b2i(e.Optional), b2i(d.Readonly), nt(d.Type))
	case PseudoObjectElementKindSetAccessor:
		d := e.AsPseudoSetAccessor()
		return fmt.Sprintf("S(n%d,o%d,s%d,%s)", ni(e.Name), b2i(e.Optional), ni(d.Signature), params([]*PseudoParameter{d.Parameter}))
	case PseudoObjectElementKindGetAccessor:
		d := e.AsPseudoGetAccessor()
		return fmt.Sprintf("G(n%d,o%d,s%d,%s)", ni(e.Name), b2i(e.Optional), ni(d.Signature), nt(d.Type))
	}
	return "?"
}
