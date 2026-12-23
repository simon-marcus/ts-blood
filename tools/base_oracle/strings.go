package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
)

// Include the pinned Node-backed tables, including the Ryu regression strings.
// Parse the Go literals so escapes and whitespace survive unchanged.
func stringFixtures() []string {
	var ss []string
	for _, file := range []string{"string_test.go", "ryu_test.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), ".ref/typescript/tsc/internal/jsnum/"+file, nil, 0)
		must(err)
		ast.Inspect(f, func(n ast.Node) bool {
			// Only the package-level stringTests, fromStringTests and ryuTests tables.
			if _, ok := n.(*ast.FuncDecl); ok {
				return false
			}
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			a, ok := cl.Type.(*ast.ArrayType)
			if !ok {
				return true
			}
			id, ok := a.Elt.(*ast.Ident)
			if !ok || id.Name != "stringTest" {
				return true
			}
			for _, v := range cl.Elts {
				el := v.(*ast.CompositeLit)
				s, err := strconv.Unquote(el.Elts[1].(*ast.BasicLit).Value)
				must(err)
				ss = append(ss, s)
			}
			return false
		})
	}
	if len(ss) != 248 {
		panic(fmt.Sprintf("inspect updated jsnum tables (%d strings)", len(ss)))
	}
	return ss
}

func checkStrings() {
	fixtures := stringFixtures()
	var data corpus
	for _, w := range floatEdgeCases() {
		data.word(w)
	}
	var state uint64 = 0x123456789abcdef0
	for range 5_000_000 {
		data.word(splitmix64(&state))
	}
	for _, s := range fixtures {
		data.word(bits(jsnum.FromString(s)))
	}
	run("floats", data, func(o *output) {
		for len(data) > 0 {
			n := number(data)
			data = data[8:]
			ctx := func() string { return fmt.Sprintf("%016x", bits(n)) }
			want := n.String()
			compare("number/string", o.str(), want, ctx)
			compare("number/roundtrip", o.word(), bits(jsnum.FromString(want)), ctx)
		}
	})
	data = nil
	for _, s := range fixtures {
		data.str(s)
	}
	for _, s := range []string{"NaN", "-Infinity", "0.0000001", "0b", "0x", "0o", "-0x10", "0x1p2", "\xff", "\x00", "1e-99999999", "-1e-99999999", "5e-324", "2.4703282292062327e-324", "2.4703282292062328e-324", "1.7976931348623158e308", "1.7976931348623159e308", "1.00000000000000011102230246251565404236316680908203125"} {
		data.str(s)
	}
	for _, p := range []struct{ prefix, digits string }{{"0x", "0123456789abcdef"}, {"0o", "01234567"}, {"0b", "01"}, {"", "0123456789"}} {
		for n := 1; n <= 1100; n++ {
			data.str(p.prefix + strings.Repeat(p.digits[len(p.digits)-1:], n))
			data.str(p.prefix + "1" + strings.Repeat("0", n) + "1")
		}
	}
	for i := range 100_000 {
		// Independent inputs, not only strings which already round-trip.
		alphabet := "0123456789"
		if i%2 == 0 {
			alphabet += ".eE+_-xob f\r\t\n"
		}
		n := int(splitmix64(&state)%350) + 1
		b := make([]byte, n)
		for j := range b {
			b[j] = alphabet[splitmix64(&state)%uint64(len(alphabet))]
		}
		s := string(b)
		if i%2 != 0 {
			j := int(splitmix64(&state) % uint64(n))
			s = "-" + s[:j] + "." + s[j:] + "e" + strconv.Itoa(i%801-400)
		}
		data.str(s)
	}
	run("numbers", data, func(o *output) {
		for len(data) > 0 {
			s := data.take()
			ctx := func() string { return strconv.Quote(s) }
			compare("number/parse", o.word(), bits(jsnum.FromString(s)), ctx)
			compare("number/literal-name", o.word(), flag(jsnum.IsNumericLiteralName(s)), ctx)
		}
	})
}
