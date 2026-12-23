// Overlay on package checker, invoked before global library discovery.
package checker

import (
	"cmp"
	"fmt"
	"strings"
)

func (c *Checker) dumpAlgebra() {
	seed := uint32(20261223)
	pick := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	pool := []*Type{c.stringType, c.numberType, c.bigintType, c.esSymbolType, c.booleanType, c.trueType, c.falseType,
		c.undefinedType, c.nullType, c.missingType, c.voidType, c.neverType, c.silentNeverType, c.unknownType, c.anyType,
		c.wildcardType, c.errorType, c.nonPrimitiveType, c.stringOrNumberType, c.numberOrBigIntType, c.zeroBigIntType,
		c.getNumberLiteralType(-1), c.zeroType, c.getNumberLiteralType(2), c.emptyStringType}
	for _, s := range algebraNames {
		pool = append(pool, c.getStringLiteralType(s))
	}

	spanCount := len(pool)
	for range 16 {
		pool = append(pool, c.getUnionType([]*Type{pool[pick(len(pool))], pool[pick(len(pool))]}))
	}
	if mixedSpans {
		spanCount = len(pool)
	}
	order := append([]*Type{}, pool...)
	for i := 0; i < 4096; i++ {
		ts := make([]*Type, 1+pick(5))
		for j := range ts {
			ts[j] = pool[pick(len(pool))]
		}
		u := c.getUnionType(ts)
		x := c.getIntersectionType(ts)
		texts := []string{algebraNames[pick(len(algebraNames))], "-", ""}
		t := c.getTemplateLiteralType(texts, []*Type{pool[pick(spanCount)], pool[pick(spanCount)]})
		for j, r := range []*Type{u, x, t} {
			fmt.Printf("%d %d %d %d %d", i, j, r.id, r.flags, r.objectFlags)
			if r.flags&TypeFlagsUnionOrIntersection != 0 {
				for _, m := range r.Types() {
					fmt.Printf(" %d", m.id)
				}
				if r.flags&TypeFlagsUnion != 0 && r.AsUnionType().origin != nil {
					fmt.Printf(" origin %d", r.AsUnionType().origin.id)
				}
			} else if r.flags&TypeFlagsTemplateLiteral != 0 {
				fmt.Printf(" %s", strings.Join(r.AsTemplateLiteralType().texts, "|"))
				for _, m := range r.Types() {
					fmt.Printf(" %d", m.id)
				}
			} else if r.flags&TypeFlagsLiteral != 0 {
				fmt.Printf(" %v", r.AsLiteralType().value)
			}
			fmt.Println()
			order = append(order, r)
		}
		a, b := order[pick(len(order))], order[pick(len(order))]
		fmt.Printf("%d 3 %d %d %d\n", i, a.id, b.id, cmp.Compare(CompareTypes(a, b), 0))
	}
}
