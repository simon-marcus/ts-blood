// Overlay for Go's package checker: see reads.blood, and compare.sh.
package checker

import (
	"fmt"
	"strconv"
	"time"
	"unsafe"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const benchN = 1 << 18

var benchTotal uint64

func measure(name string, f func(i int) uint64) {
	fmt.Print(name)
	for _, step := range []int{1, 100_003} {
		best := time.Hour
		for range 5 {
			start := time.Now()
			at := 0
			for range benchN {
				benchTotal ^= f(at)
				at = (at + step) & (benchN - 1)
			}
			best = min(best, time.Since(start))
		}
		fmt.Printf(" %.1f", float64(best.Nanoseconds())/benchN)
	}
	fmt.Println()
}

func BenchReads(options *core.CompilerOptions) {
	c, _ := NewChecker(&emptyProgram{options: options}, nil)
	var types []*Type
	var symbols []*ast.Symbol
	start := time.Now()
	for range benchN {
		s := c.newSymbol(ast.SymbolFlagsProperty, "name")
		t := c.newObjectType(ObjectFlagsAnonymous, s)
		c.valueSymbolLinks.Get(s).resolvedType = t
		symbols = append(symbols, s)
		types = append(types, t)
	}
	fmt.Println("make a symbol, its links and a type:", time.Since(start).Nanoseconds()/benchN)
	table := &ast.SymbolMap{}
	var names []string
	for i := range 32 {
		names = append(names, "member"+strconv.Itoa(i))
		table.Set(names[i], symbols[i])
	}
	key := func(a, b *Type) CacheHashKey {
		k, _ := getRelationKey(a, b, IntersectionStateNone, false, false)
		return k
	}
	next := func(i int) *Type { return types[i&(benchN-1)] }
	var lists [][]*Type
	instantiations := map[CacheHashKey]*Type{}
	for i := range benchN {
		c.assignableRelation.set(key(types[i], next(i+1)), 1)
		lists = append(lists, []*Type{types[i], next(i * 7), next(i * 31), next(i * 131)})
		instantiations[getTypeListKey(lists[i])] = types[i]
	}
	id := func(t *Type) uint64 {
		return uint64(uintptr(unsafe.Pointer(t)))
	}
	measure("loop", func(i int) uint64 { return id(types[i]) })
	measure("type.flags", func(i int) uint64 { return uint64(types[i].flags) })
	measure("type.AsObjectType().target", func(i int) uint64 { return id(types[i].AsObjectType().target) })
	measure("type.symbol.flags", func(i int) uint64 { return uint64(types[i].symbol.Flags()) })
	measure("symbol.Name", func(i int) uint64 { return uint64(len(symbols[i].Name())) })
	measure("valueSymbolLinks.resolvedType", func(i int) uint64 { return id(c.valueSymbolLinks.Get(symbols[i]).resolvedType) })
	measure("members[name], 32 members", func(i int) uint64 { return uint64(table.Get(names[i&31]).Flags()) })
	measure("relation, a hit", func(i int) uint64 { return uint64(c.assignableRelation.get(key(types[i], next(i+1)))) })
	measure("relation, a miss", func(i int) uint64 { return uint64(c.assignableRelation.get(key(types[i], next(i+2)))) })
	measure("getTypeListKey, 4 types", func(i int) uint64 { return getTypeListKey(lists[i]).Lo })
	measure("instantiations[key of 4 types]", func(i int) uint64 { return id(instantiations[getTypeListKey(lists[i])]) })
}
