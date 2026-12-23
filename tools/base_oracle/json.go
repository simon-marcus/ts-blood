package main

import (
	"encoding/json/jsontext"
	v2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/json"
)

// orderedValue mirrors base.json.Value using Go's OrderedMap so Go preserves key order identically.
type orderedValue struct {
	val any
}

func (v *orderedValue) UnmarshalJSONFrom(dec *json.Decoder) error {
	switch dec.PeekKind() {
	case 'n':
		_, err := dec.ReadToken()
		v.val = nil
		return err
	case '{':
		var obj collections.OrderedMap[string, orderedValue]
		if err := json.UnmarshalDecode(dec, &obj); err != nil {
			return err
		}
		v.val = &obj
		return nil
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		arr := make([]orderedValue, 0)
		for dec.PeekKind() != ']' {
			var elem orderedValue
			if err := json.UnmarshalDecode(dec, &elem); err != nil {
				return err
			}
			arr = append(arr, elem)
		}
		_, err := dec.ReadToken()
		v.val = arr
		return err
	default:
		return json.UnmarshalDecode(dec, &v.val)
	}
}

func (v orderedValue) MarshalJSONTo(enc *json.Encoder) error {
	return json.MarshalEncode(enc, v.val)
}

// Map typed json/v2 errors to the public JsonError fields. Never group
// arbitrary failures into a shared "invalid" result.
func jsonError(err error) (string, uint64) {
	var syn *jsontext.SyntacticError
	var sem *v2.SemanticError
	if errors.As(err, &syn) {
		msg := syn.Err.Error()
		off := uint64(syn.ByteOffset)
		switch {
		case errors.Is(syn, io.ErrUnexpectedEOF):
			return "UnexpectedEof", off
		case syn.Err == jsontext.ErrDuplicateName:
			return "DuplicateKey", off
		case msg == "invalid UTF-8":
			return "InvalidUtf8", off
		case msg == "exceeded max depth":
			return "MaxDepth", off
		case strings.HasPrefix(msg, "invalid surrogate pair"):
			return "InvalidSurrogate", off
		case strings.HasPrefix(msg, "invalid escape sequence"):
			return "InvalidEscape", off
		case strings.Contains(msg, "after top-level value"):
			return "TrailingData", off
		case strings.Contains(msg, " in number"):
			return "InvalidNumber", off
		case strings.Contains(msg, " in string"):
			return "InvalidString", off
		case msg == "object member name must be a string", strings.HasPrefix(msg, "invalid character"):
			return "UnexpectedByte", off
		}
	}
	if errors.As(err, &sem) && errors.Is(err, strconv.ErrRange) {
		return "InvalidNumber", uint64(sem.ByteOffset)
	}
	panic(fmt.Sprintf("unclassified JSON error %T %v", err, err))
}

// Compare the parsed values independently of the writers, including raw
// float bits, object order and duplicate replacement.
func (v orderedValue) encode(c *corpus) {
	switch x := v.val.(type) {
	case nil:
		c.word(0)
	case bool:
		c.word(1)
		c.word(flag(x))
	case float64:
		c.word(2)
		c.word(math.Float64bits(x))
	case string:
		c.word(3)
		c.str(x)
	case []orderedValue:
		c.word(4)
		c.word(uint64(len(x)))
		for _, e := range x {
			e.encode(c)
		}
	case *collections.OrderedMap[string, orderedValue]:
		c.word(5)
		c.word(uint64(x.Size()))
		for k, e := range x.Entries() {
			c.str(k)
			e.encode(c)
		}
	default:
		panic(fmt.Sprintf("unexpected JSON type %T", x))
	}
}

func checkJSON(paths []string) {
	cases := []string{"", " ", "\xef\xbb\xbf{}", "\x00", "0", "-0.0", "0e+9", "1e1000", "1e-1000", "[1e1000]", "1.7976931348623157e308", "5e-324", "-2.5e-324", "9007199254740993", "0x1", "01", "[01]", "-", "--", "1.", "1.e", "1e", "1e+", "1.2e-", "true false", "tr", "tX", "nulk", "NaN", "undefined", "{}", "[]", "{", "[", "[1 ", "[1,]", "[1,  ]", "[1,,2]", "[1 2]", "[}", "{a:2}", "null", "true", "false",
		`{"a":0,"a":1}`, `{"a":0,"b":2,"\u0061":3}`, `[{"a":{"x":1},"a":{"y":2}}]`, `{"x":1,}`, `{"a":0,"a":}`, `{"a" 1}`, `"\x"`, `"\uD800"`, `"\uDC00"`, `"\uD800\u0000"`, `"\uDC00\uD800"`, `"\ud800\udc00"`, `"\u1x"`, `"\u00q1"`, `"\n\r\/\t\b\f\u0000"`, "\"a\xff\"", "\"a\xff\\n\"", "\"a\\n\xff\"", "\"a\xf0\x90", "\"a\x00\"",
		strings.Repeat("[", 10001), strings.Repeat("[", 128) + "-0" + strings.Repeat("]", 128)}
	for _, seed := range []string{`{"a":[false,null,true,-123.45e+67,"\uD800\uDC00","💡","a\n"]}`, `["\uDC00\uD800"]`, `{"a":2,"a":3}`} {
		for i := range len(seed) {
			cases = append(cases, seed[:i])
			for _, b := range []byte{0, 0xff, ',', '"', '}', ']', ' ', '0', '\\'} {
				cases = append(cases, seed[:i]+string([]byte{b})+seed[i+1:])
			}
		}
	}
	// Ordered trees with arbitrary finite doubles, repeated escaped names,
	// empty containers, embedded controls and supplementary characters.
	var state uint64 = 0xabc123
	for i := range 10_000 {
		n := math.Float64frombits(splitmix64(&state))
		if !math.IsNaN(n) && !math.IsInf(n, 0) {
			num := strconv.FormatFloat(n, 'g', -1, 64)
			tail := ""
			if i%3 == 0 {
				tail = `,"\u007a":{"last":true}`
			}
			cases = append(cases, `{"z":[null,{},[],false,`+num+`],"A":{"💡":"\u0000\n\u2029"}`+tail+"}")
		} else {
			// JSON rejects non-finite number tokens.
			cases = append(cases, strconv.FormatFloat(n, 'g', -1, 64))
		}
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		must(err)
		cases = append(cases, string(b))
	}
	var data corpus
	for _, s := range cases {
		data.str(s)
	}
	run("json", data, func(o *output) {
		for i, s := range cases {
			for _, dup := range []bool{false, true} {
				prefix := "json/strict/"
				if dup {
					prefix = "json/duplicates/"
				}
				ctx := func() string {
					if j := i - (len(cases) - len(paths)); j >= 0 {
						return paths[j]
					}
					return fmt.Sprintf("%.120q", s)
				}
				var v orderedValue
				err := json.Unmarshal([]byte(s), &v, json.AllowDuplicateNames(dup))
				got := o.str()
				want := "OK"
				var off uint64
				if err != nil {
					want, off = jsonError(err)
					want = "JsonErrorKind." + want
				}
				compare(prefix+"status", got, want, ctx)
				if got != "OK" {
					compare(prefix+"offset", o.word(), off, ctx)
					continue
				}
				if err != nil {
					// Already counted the unexpected parse success. Drain all four
					// fields without inventing a Go value for the rejected input.
					for range 4 {
						o.str()
					}
					continue
				}
				var tree corpus
				v.encode(&tree)
				compare(prefix+"tree", o.str(), string(tree), ctx)
				compact, err := json.Marshal(v)
				must(err)
				compare(prefix+"compact", o.str(), string(compact), ctx)
				indent, err := json.MarshalIndent(v, "", "  ")
				must(err)
				compare(prefix+"indent", o.str(), string(indent), ctx)
				custom, err := json.MarshalIndent(v, " ", "\t")
				must(err)
				compare(prefix+"prefix", o.str(), string(custom), ctx)
			}
		}
	})
}

// At the limit, compare compact output separately. Indentation here would
// require quadratic space and obscure whether parsing itself is stack-safe.
func checkDepth() {
	var data corpus
	for _, pair := range [][2]string{{"[", "]"}, {`{"k":`, "}"}} {
		data.str(strings.Repeat(pair[0], 10_000) + "0" + strings.Repeat(pair[1], 10_000))
	}
	run("depth", data, func(o *output) {
		for len(data) > 0 {
			s := data.take()
			var v orderedValue
			must(json.Unmarshal([]byte(s), &v))
			b, err := json.Marshal(v)
			must(err)
			compare("json/depth-10000", o.str(), string(b), func() string { return s[:1] })
		}
	})
}
