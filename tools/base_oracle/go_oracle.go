// The Go driver owns the inputs. Blood returns raw little-endian words and
// length-prefixed byte strings, so signed zeros, NaN payloads, invalid UTF-8
// and arbitrary line breaks all survive the comparison.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
)

type corpus []byte

func (c *corpus) word(x uint64) { *c = binary.LittleEndian.AppendUint64(*c, x) }

func (c *corpus) str(s string) {
	c.word(uint64(len(s)))
	*c = append(*c, s...)
}

func (c *corpus) pair(x, y float64) {
	c.word(math.Float64bits(x))
	c.word(math.Float64bits(y))
}

func (c *corpus) take() string {
	n := binary.LittleEndian.Uint64(*c)
	s := string((*c)[8 : 8+n])
	*c = (*c)[8+n:]
	return s
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

type result struct{ checks, differences int }

var totals = map[string]*result{}

type output struct {
	*bufio.Reader
	buf [8]byte
}

func (o *output) word() uint64 {
	_, err := io.ReadFull(o, o.buf[:])
	must(err)
	return binary.LittleEndian.Uint64(o.buf[:])
}

func (o *output) str() string {
	n := o.word()
	if n > 1<<30 {
		panic("impossible string length")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(o, b)
	must(err)
	return string(b)
}

func run(mode string, data corpus, check func(*output)) {
	path := os.Args[2] + "/cases"
	must(os.WriteFile(path, data, 0600))
	cmd := exec.Command(os.Args[1], mode, path)
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	o := &output{Reader: bufio.NewReaderSize(pipe, 1<<16)}
	if arch := o.str(); arch != runtime.GOARCH {
		panic("Blood architecture " + arch + " differs from Go " + runtime.GOARCH)
	}
	check(o)
	if _, err = o.ReadByte(); err != io.EOF {
		panic(fmt.Sprintf("%s: trailing output or read error: %v", mode, err))
	}
	must(cmd.Wait())
}

func compare[T comparable](kind string, got, want T, context func() string) {
	r := totals[kind]
	if r == nil {
		r = &result{}
		totals[kind] = r
	}
	r.checks++
	if got != want {
		r.differences++
		fmt.Fprintf(os.Stderr, "%s #%d %s: blood=%#v go=%#v\n", kind, r.checks, context(), got, want)
	}
}

func bits(n jsnum.Number) uint64 { return math.Float64bits(float64(n)) }

func number(b []byte) jsnum.Number {
	return jsnum.Number(math.Float64frombits(binary.LittleEndian.Uint64(b)))
}

func splitmix64(state *uint64) uint64 {
	*state += 0x9e3779b97f4a7c15
	z := *state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func floatEdgeCases() []uint64 {
	out := []uint64{
		0,
		0x8000000000000000,
		0x7ff0000000000000,
		0xfff0000000000000,
		0x7ff8000000000000,
		1,
		0x8000000000000001,
		0x000fffffffffffff,
		0x0010000000000000,
		0x7fefffffffffffff,
		0xffefffffffffffff,
		0x3ff0000000000000,
		0xbff0000000000000,
		math.Float64bits(1e-6),
		math.Float64bits(1e-7),
		math.Float64bits(1e20),
		math.Float64bits(1e21),
		math.Float64bits(9007199254740991.0),
		math.Float64bits(9007199254740992.0),
		math.Float64bits(-9007199254740991.0),
		math.Float64bits(-9007199254740992.0),
		math.Float64bits(0.1),
		math.Float64bits(0.2),
		math.Float64bits(0.3),
		math.Float64bits(math.Pi),
		math.Float64bits(math.E),
	}
	for exp := uint64(0); exp <= 2046; exp++ {
		base := exp << 52
		out = append(out, base, base|1, base|0x000fffffffffffff, base|0x0008000000000000)
	}
	for e := -323; e <= 308; e++ {
		f, err := strconv.ParseFloat(fmt.Sprintf("1e%d", e), 64)
		must(err)
		b := math.Float64bits(f)
		out = append(out, b)
		if b > 0 {
			out = append(out, b-1)
		}
		if b < 0x7fefffffffffffff {
			out = append(out, b+1)
		}
	}
	return out
}

func checkPairs(group string, data corpus, ops bool) {
	mode := "pow"
	if ops {
		mode = "ops"
	}
	run(mode, data, func(o *output) {
		for len(data) > 0 {
			x, y := number(data), number(data[8:])
			data = data[16:]
			ctx := func() string { return fmt.Sprintf("x=%s (%016x) y=%s (%016x)", x, bits(x), y, bits(y)) }
			if ops {
				check := func(name string, want jsnum.Number) { compare(name, o.word(), bits(want), ctx) }
				check("not", x.BitwiseNOT())
				check("and", x.BitwiseAND(y))
				check("or", x.BitwiseOR(y))
				check("xor", x.BitwiseXOR(y))
				check("left", x.LeftShift(y))
				check("signed-right", x.SignedRightShift(y))
				check("unsigned-right", x.UnsignedRightShift(y))
				check("remainder", x.Remainder(y))
				check("floor", x.Floor())
				check("abs", x.Abs())
				// Go's conversions are private. These identities expose their results.
				check("int32", x.BitwiseOR(0))
				check("uint32", x.UnsignedRightShift(0))
			}
			compare("math.Pow/"+group, o.word(), math.Float64bits(math.Pow(float64(x), float64(y))), ctx)
			compare("Exponentiate/"+group, o.word(), bits(x.Exponentiate(y)), ctx)
		}
	})
}

func checkPowers() {
	var data corpus
	edges := []float64{0, math.Copysign(0, -1), math.NaN(), math.Float64frombits(0xfff0000000000001), math.Inf(1), math.Inf(-1),
		1, -1, 2, -2, 3, -3, 4, -4, 5, -5, 7, 9, 10, -10, 15, 18, -18, 31, 32, 33, 34, 100, 123, 200, 210, 308, 1.1, 1.2, 0.1, 0.2, 0.3, 0.5, -0.5, 1.5, -1.5, 5.5, -5.5,
		0x1p31, -0x1p31, 0x1p32, -0x1p32, 0x1p53, -0x1p53, 0x1p53 - 1, 0x1p63, -0x1p63, 0x1.fffffffffffffp62, math.MaxFloat64, -math.MaxFloat64, math.SmallestNonzeroFloat64, 0x1p-1022, math.Sqrt2 / 2}
	for _, x := range edges {
		for _, y := range edges {
			data.pair(x, y)
		}
	}
	var state uint64 = 0xfeedfacecafebeef
	next := func() uint64 { return splitmix64(&state) }
	for i := range 100_000 {
		x, y := math.Float64frombits(next()), math.Float64frombits(next())
		if i%5 == 0 {
			x, y = float64(next()%200)-100, float64(next()%400)
		}
		data.pair(x, y)
	}
	checkPairs("ops", data, true)
	// Every small integer base and exponent in [-500,500], including negatives.
	data = make(corpus, 0, 32_000_000)
	for x := -500; x <= 500; x++ {
		for y := -500; y <= 500; y++ {
			data.pair(float64(x), float64(y))
		}
	}
	checkPairs("integers", data, false)
	for _, group := range []string{"tenths", "hundredths", "negative-integers", "random-bits", "limits", "subnormals", "near-one", "large-integers", "fractional"} {
		data = data[:0]
		for i := range 1_000_000 {
			a, b := next(), next()
			switch group {
			case "tenths":
				data.pair(float64(i/1000+1)/10, float64(i%1000-500)/10)
			case "hundredths":
				data.pair(float64(a%100000+1)/100, float64(int(b%20001)-10000)/100)
			case "negative-integers":
				data.pair(float64(int(a%200001)-100000)/100, -float64(1+b%150))
			case "random-bits":
				data.pair(math.Float64frombits(a), math.Float64frombits(b))
			case "limits":
				x := float64(101+a%100000) / 100
				y := []float64{1024, -1022, -1074, -1075}[i%4] / math.Log2(x)
				data.pair(x, math.Float64frombits(math.Float64bits(y)+b%65-32))
			case "subnormals":
				data.pair(math.Float64frombits(a&0x000fffffffffffff), float64(int(b%40001)-20000)/10000)
			case "near-one":
				data.pair(math.Float64frombits(math.Float64bits(1)+a%2049-1024), float64(int64(b)>>uint(i%52)))
			case "large-integers":
				data.pair(float64(int64(a)), float64(b%20))
			case "fractional":
				data.pair(math.Float64frombits(a>>1), float64(int64(b))/0x1p62)
			}
		}
		checkPairs(group, data, false)
	}
}

// Log and Log2 on positive finite inputs, Exp over the entire interval
// reachable from Pow. Check intermediate bits even when the final result
// overflows or rounds away the difference.
func checkMath() {
	var data corpus
	var state uint64 = 0xb64c931acc9e
	for i := range 1_000_000 {
		u := splitmix64(&state)
		x := math.Float64frombits(1 + u%0x7fefffffffffffff)
		switch i % 5 {
		case 0:
			x = math.Float64frombits(1 + u%0x000fffffffffffff)
		case 1:
			x = math.Float64frombits(math.Float64bits(math.Sqrt2/2) + u%4097 - 2048)
		case 2:
			x = math.Float64frombits(math.Float64bits(1) + u%8193 - 4096)
		}
		z := float64(int64(splitmix64(&state))) / 0x1p63 * 373
		// Probe either side of the argument reduction boundaries.
		if i%8 == 0 && i%1075 != 537 {
			z = math.Float64frombits(math.Float64bits(float64(i%1075-537)*math.Ln2/2) + u%17 - 8)
		}
		data.pair(x, z)
	}
	run("math", data, func(o *output) {
		for len(data) > 0 {
			x, z := float64(number(data)), float64(number(data[8:]))
			data = data[16:]
			ctx := func() string { return fmt.Sprintf("x=%g z=%g", x, z) }
			compare("math.Log", o.word(), math.Float64bits(math.Log(x)), ctx)
			compare("math.Log2", o.word(), math.Float64bits(math.Log2(x)), ctx)
			compare("math.Exp", o.word(), math.Float64bits(math.Exp(z)), ctx)
		}
	})
}

func main() {
	fmt.Printf("%s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	ts, docs := realFiles()
	checkMath()
	checkDepth()
	checkJSON(docs)
	checkStrings()
	checkSemver()
	checkPowers()
	checkUnicode()
	checkBytes()
	checkFiles(ts)
	names := []string{}
	for k := range totals {
		names = append(names, k)
	}
	sort.Strings(names)
	failures := 0
	pairs := 0
	for _, k := range names {
		r := totals[k]
		fmt.Printf("%-30s %9d checked %d differences\n", k, r.checks, r.differences)
		failures += r.differences
		if strings.HasPrefix(k, "Exponentiate/") {
			pairs += r.checks
		}
	}
	fmt.Printf("%d power pairs, %d total differences across all checks\n", pairs, failures)
	if pairs < 10_000_000 {
		panic("incomplete power corpus")
	}
	if failures != 0 {
		os.Exit(1)
	}
}
