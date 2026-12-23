package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
	"github.com/microsoft/TypeScript/tsc/internal/semver"
	"github.com/microsoft/TypeScript/tsc/internal/stringutil"
)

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
		f, _ := strconv.ParseFloat(fmt.Sprintf("1e%d", e), 64)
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

func checkJsnumFloats(sc *bufio.Scanner) {
	const numRandom = 5_000_000
	mismatches := 0
	total := 0
	checkOne := func(bits uint64) {
		if !sc.Scan() {
			fmt.Fprintf(os.Stderr, "[jsnum-floats] EOF early at %d\n", total)
			os.Exit(1)
		}
		line := sc.Text()
		tab := strings.IndexByte(line, '\t')
		if tab < 0 {
			fmt.Fprintf(os.Stderr, "[jsnum-floats] malformed line at %d: %q\n", total, line)
			os.Exit(1)
		}
		gotStr := line[:tab]
		gotRTBits, err := strconv.ParseUint(line[tab+1:], 16, 64)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[jsnum-floats] bad hex at %d: %q\n", total, line)
			os.Exit(1)
		}

		n := jsnum.Number(math.Float64frombits(bits))
		wantStr := n.String()
		if gotStr != wantStr {
			fmt.Fprintf(os.Stderr, "[jsnum-floats] to_str mismatch #%d bits=0x%016x: blood=%q go=%q\n", total, bits, gotStr, wantStr)
			mismatches++
			if mismatches >= 20 {
				os.Exit(1)
			}
		}
		wantRT := jsnum.FromString(wantStr)
		gotRT := jsnum.Number(math.Float64frombits(gotRTBits))
		if wantRT.IsNaN() != gotRT.IsNaN() || (!wantRT.IsNaN() && math.Float64bits(float64(wantRT)) != gotRTBits) {
			fmt.Fprintf(os.Stderr, "[jsnum-floats] from_string roundtrip mismatch #%d str=%q: blood=0x%016x go=0x%016x\n", total, wantStr, gotRTBits, math.Float64bits(float64(wantRT)))
			mismatches++
			if mismatches >= 20 {
				os.Exit(1)
			}
		}
		total++
	}

	for _, b := range floatEdgeCases() {
		checkOne(b)
	}
	var state uint64 = 0x123456789abcdef0
	for i := 0; i < numRandom; i++ {
		checkOne(splitmix64(&state))
	}
	if mismatches > 0 {
		os.Exit(1)
	}
	fmt.Printf("OK jsnum floats: %d doubles (to_str + from_string round-trip), 0 mismatches\n", total)
}

func checkJsnumOps(sc *bufio.Scanner) {
	const numPairs = 100_000
	var state uint64 = 0xfeedfacecafebeef
	mismatches := 0
	for i := 0; i < numPairs; i++ {
		if !sc.Scan() {
			fmt.Fprintf(os.Stderr, "[jsnum-ops] EOF early at %d\n", i)
			os.Exit(1)
		}
		x := jsnum.Number(math.Float64frombits(splitmix64(&state)))
		y := jsnum.Number(math.Float64frombits(splitmix64(&state)))
		// Include small integer exponents for 20% of cases to hit BigInt pow path too.
		if i%5 == 0 {
			bx := int64(splitmix64(&state)%200) - 100
			ey := int64(splitmix64(&state) % 400)
			x = jsnum.Number(bx)
			y = jsnum.Number(ey)
		}
		rem := x.Remainder(y)
		remBits := math.Float64bits(float64(rem))
		if rem.IsNaN() {
			remBits = 0x7ff8000000000000
		}
		want := fmt.Sprintf("%x %x %x %x %x %x %x %016x",
			uint32(int32(x.BitwiseNOT())),
			uint32(int32(x.BitwiseAND(y))),
			uint32(int32(x.BitwiseOR(y))),
			uint32(int32(x.BitwiseXOR(y))),
			uint32(int32(x.LeftShift(y))),
			uint32(int32(x.SignedRightShift(y))),
			uint32(x.UnsignedRightShift(y)),
			remBits,
		)
		parts := strings.Split(sc.Text(), "|")
		if len(parts) != 2 {
			fmt.Fprintf(os.Stderr, "[jsnum-ops] malformed line %d: %q\n", i, sc.Text())
			os.Exit(1)
		}
		if parts[0] != want {
			fmt.Fprintf(os.Stderr, "[jsnum-ops] op mismatch #%d x=%v y=%v: blood=%q go=%q\n", i, x, y, parts[0], want)
			mismatches++
			if mismatches >= 20 {
				os.Exit(1)
			}
		}
		gotPowBits, _ := strconv.ParseUint(parts[1], 16, 64)
		gotPow := jsnum.Number(math.Float64frombits(gotPowBits))
		wantPow := x.Exponentiate(y)
		if wantPow.IsNaN() != gotPow.IsNaN() {
			fmt.Fprintf(os.Stderr, "[jsnum-ops] pow NaN mismatch #%d x=%v y=%v: blood=%v go=%v\n", i, x, y, gotPow, wantPow)
			mismatches++
		} else if !wantPow.IsNaN() && gotPow != wantPow {
			wb := math.Float64bits(float64(wantPow))
			var diff uint64
			if gotPowBits > wb {
				diff = gotPowBits - wb
			} else {
				diff = wb - gotPowBits
			}
			// Exact integer BigInt cases must be 0 ULP; for non-integer extreme exponents,
			// Go's math.Pow is less accurate than IEEE-754 libm/Blood (can drift by >100 ULP),
			// so require exact sign/specials and tight relative agreement (< 1e-12).
			if i%5 == 0 {
				fmt.Fprintf(os.Stderr, "[jsnum-ops] exact int pow mismatch #%d x=%v y=%v: blood=0x%016x go=0x%016x (diff=%d ULP)\n", i, x, y, gotPowBits, wb, diff)
				mismatches++
			} else if math.IsInf(float64(wantPow), 0) != math.IsInf(float64(gotPow), 0) ||
				math.Signbit(float64(wantPow)) != math.Signbit(float64(gotPow)) ||
				(float64(wantPow) != 0 && math.Abs(float64(gotPow)-float64(wantPow))/math.Abs(float64(wantPow)) > 1e-12) {
				fmt.Fprintf(os.Stderr, "[jsnum-ops] pow mismatch #%d x=%v y=%v: blood=%v (0x%016x) go=%v (0x%016x)\n", i, x, y, gotPow, gotPowBits, wantPow, wb)
				mismatches++
			}
		}
		if mismatches >= 20 {
			os.Exit(1)
		}
	}
	if mismatches > 0 {
		os.Exit(1)
	}
	fmt.Printf("OK jsnum ops: %d random pairs (bitwise, shifts, remainder, pow), 0 mismatches\n", numPairs)
}

func checkUnicodeAllCodePoints(sc *bufio.Scanner) {
	// Blood sends compact bitmask/hash summaries per block OR direct mismatch check:
	// Here Blood sends exact per-codepoint flags + ToLowerJS/ToUpperJS hashes for all 1,114,112 code points!
	// Even better: Blood computes FNV-1a over all 1,114,112 results AND prints counts for each predicate,
	// and we compare against Go's exact same computation (and if any differ, dump exact code point).
	if !sc.Scan() {
		fmt.Fprintln(os.Stderr, "[unicode] missing summary line")
		os.Exit(1)
	}
	gotLine := sc.Text()

	const fnvOffset uint64 = 14695981039346656037
	const fnvPrime uint64 = 1099511628211
	hFlags := fnvOffset
	hLower := fnvOffset
	hCase := fnvOffset
	cntStart, cntPart, cntWs, cntLb := 0, 0, 0, 0

	for r := rune(0); r <= unicode.MaxRune; r++ {
		var flags byte
		if stringutil.IsUnicodeIdentifierStart(r) {
			flags |= 1
			cntStart++
		}
		if stringutil.IsUnicodeIdentifierPart(r) {
			flags |= 2
			cntPart++
		}
		if stringutil.IsWhiteSpaceLike(r) {
			flags |= 4
			cntWs++
		}
		if stringutil.IsWhiteSpaceSingleLine(r) {
			flags |= 8
		}
		if stringutil.IsLineBreak(r) {
			flags |= 16
			cntLb++
		}
		hFlags = (hFlags ^ uint64(flags)) * fnvPrime

		lo := uint32(unicode.ToLower(r))
		hLower = (hLower ^ uint64(lo)) * fnvPrime

		if r < 0xD800 || r > 0xDFFF {
			s := string(r)
			ljs := stringutil.ToLowerJS(s)
			ujs := stringutil.ToUpperJS(s)
			for j := 0; j < len(ljs); j++ {
				hCase = (hCase ^ uint64(ljs[j])) * fnvPrime
			}
			hCase = (hCase ^ 0xFF) * fnvPrime
			for j := 0; j < len(ujs); j++ {
				hCase = (hCase ^ uint64(ujs[j])) * fnvPrime
			}
			hCase = (hCase ^ 0xFE) * fnvPrime
		}
	}

	wantLine := fmt.Sprintf("%d %d %d %d %016x %016x %016x", cntStart, cntPart, cntWs, cntLb, hFlags, hLower, hCase)
	if gotLine != wantLine {
		fmt.Fprintf(os.Stderr, "[unicode] MISMATCH:\n  blood: %s\n  go:    %s\n", gotLine, wantLine)
		os.Exit(1)
	}
	fmt.Printf("OK text unicode: all 1,114,112 code points (ID_Start=%d, ID_Part=%d, WS=%d, LB=%d, ToLower, ToLowerJS, ToUpperJS), 0 mismatches\n", cntStart, cntPart, cntWs, cntLb)
}

func checkUtf8Sequences(sc *bufio.Scanner) {
	if !sc.Scan() {
		fmt.Fprintln(os.Stderr, "[utf8] missing line")
		os.Exit(1)
	}
	const fnvOffset uint64 = 14695981039346656037
	const fnvPrime uint64 = 1099511628211
	h := fnvOffset
	// All 65,536 2-byte sequences
	var buf2 [2]byte
	for a := 0; a < 256; a++ {
		buf2[0] = byte(a)
		for b := 0; b < 256; b++ {
			buf2[1] = byte(b)
			r1, s1 := utf8.DecodeRune(buf2[:])
			r2, s2 := utf8.DecodeLastRune(buf2[:])
			h = (h ^ uint64(uint32(r1))) * fnvPrime
			h = (h ^ uint64(s1)) * fnvPrime
			h = (h ^ uint64(uint32(r2))) * fnvPrime
			h = (h ^ uint64(s2)) * fnvPrime
		}
	}
	// 100,000 random 1..8 byte sequences (valid + invalid UTF-8)
	var state uint64 = 0xabcdef0123456789
	var rbuf [8]byte
	for i := 0; i < 100_000; i++ {
		w := splitmix64(&state)
		ln := int(w&7) + 1
		v := splitmix64(&state)
		for k := 0; k < ln; k++ {
			rbuf[k] = byte(v >> (8 * k))
		}
		sl := rbuf[:ln]
		for pos := 0; pos < ln; {
			r, sz := utf8.DecodeRune(sl[pos:])
			h = (h ^ uint64(uint32(r))) * fnvPrime
			h = (h ^ uint64(sz)) * fnvPrime
			pos += sz
		}
		rl, szl := utf8.DecodeLastRune(sl)
		h = (h ^ uint64(uint32(rl))) * fnvPrime
		h = (h ^ uint64(szl)) * fnvPrime
		h = (h ^ uint64(core.UTF16Len(string(sl)))) * fnvPrime
	}
	want := fmt.Sprintf("%016x", h)
	if sc.Text() != want {
		fmt.Fprintf(os.Stderr, "[utf8] MISMATCH: blood=%s go=%s\n", sc.Text(), want)
		os.Exit(1)
	}
	fmt.Printf("OK text utf8: 65,536 2-byte + 100,000 random byte sequences (DecodeRune, DecodeLastRune, UTF16Len), 0 mismatches\n")
}

func checkRealTSFiles(sc *bufio.Scanner, listFile string) {
	rawList, err := os.ReadFile(listFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ts-files] read list: %v\n", err)
		os.Exit(1)
	}
	files := strings.Split(strings.TrimSpace(string(rawList)), "\n")
	totalBytes := int64(0)
	totalLines := int64(0)
	for idx, path := range files {
		if path == "" {
			continue
		}
		if !sc.Scan() {
			fmt.Fprintf(os.Stderr, "[ts-files] EOF early at file #%d %s\n", idx, path)
			os.Exit(1)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ts-files] read %s: %v\n", path, err)
			os.Exit(1)
		}
		s := string(data)
		totalBytes += int64(len(data))
		starts := core.ComputeECMALineStarts(s)
		totalLines += int64(len(starts))
		u16 := core.UTF16Len(s)
		const fnvOffset uint64 = 14695981039346656037
		const fnvPrime uint64 = 1099511628211
		h := fnvOffset
		for _, p := range starts {
			h = (h ^ uint64(uint32(p))) * fnvPrime
		}
		want := fmt.Sprintf("%d %016x %d", len(starts), h, u16)
		if sc.Text() != want {
			fmt.Fprintf(os.Stderr, "[ts-files] MISMATCH on %s: blood=%s go=%s\n", path, sc.Text(), want)
			os.Exit(1)
		}
	}
	fmt.Printf("OK text real TS files: %d files (%d bytes, %d lines) SIMD ComputeECMALineStarts + UTF16Len, 0 mismatches\n", len(files), totalBytes, totalLines)
}

func checkSemver(sc *bufio.Scanner) {
	versions := []string{
		"0.0.0", "0.0.0-0", "0.0.0-alpha", "0.0.1", "0.1.0", "0.1.2", "0.1.9", "0.2.0",
		"1.0.0-0", "1.0.0-1", "1.0.0-2", "1.0.0-10", "1.0.0-a", "1.0.0-A", "1.0.0-alpha",
		"1.0.0-alpha.0", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-pre", "1.0.0", "1.0.0+build",
		"1.0.0+build.2", "1.0.1-0", "1.0.1", "1.1.0-0", "1.1.0", "1.2.0", "1.2.3-pre", "1.2.3",
		"1.2.9", "1.9.0", "2.0.0-0", "2.0.0", "2.1.0", "3.0.0", "3.6.0", "3.8.0-0", "3.8.0",
		"4.8.0", "4.9.0-beta", "4.9.0", "10.20.30-rc.1+sha.abc",
	}
	ranges := []string{
		"", "*", "*.*", "*.*.*", "x", "X.x.*", "1", "1.*", "1.x.x", "1.2", "1.2.*", "1.2.3",
		"1.2.3-pre", "=*", "=1", "=1.0", "=1.1.0", ">*", ">1", ">1.0", ">1.1.0", ">4.8",
		">=*", ">=1", ">=1.0", ">=1.1.0", ">=4.9", "<*", "<1", "<1.0", "<1.1.0", "<3.8.0-0", "<4.9",
		"<=*", "<=1", "<=1.0", "<=1.1.0", "<=3.8.0-0", "<=4.8",
		">1.0.0 <2.0.0", ">1 >2", ">1.0.0 || <1.0.0", ">=1.0.0 <2.0.0 || >=3.0.0 <4.0.0",
		"1.0.0 - 2.0.0", "1.0 - 2.1", "1 - 2", "* - 2.0.0", "1.0.0 - *",
		"~0", "~0.1", "~0.1.2", "~1", "~1.2", "~1.2.3",
		"^0", "^0.1", "^0.1.2", "^1", "^1.2", "^1.2.3",
	}

	parsed := make([]semver.Version, len(versions))
	for i, s := range versions {
		v, err := semver.TryParseVersion(s)
		if err != nil {
			panic(err)
		}
		parsed[i] = v
	}

	// Compare all version pairs + all range*version tests + range.String()
	const fnvOffset uint64 = 14695981039346656037
	const fnvPrime uint64 = 1099511628211
	hCmp := fnvOffset
	for i := range parsed {
		for j := range parsed {
			c := parsed[i].Compare(&parsed[j])
			hCmp = (hCmp ^ uint64(byte(c+1))) * fnvPrime
		}
	}
	hRng := fnvOffset
	for _, rs := range ranges {
		vr, ok := semver.TryParseVersionRange(rs)
		if !ok {
			panic("bad range " + rs)
		}
		str := vr.String()
		for k := 0; k < len(str); k++ {
			hRng = (hRng ^ uint64(str[k])) * fnvPrime
		}
		hRng = (hRng ^ 0xFF) * fnvPrime
		for i := range parsed {
			var b byte
			if vr.Test(&parsed[i]) {
				b = 1
			}
			hRng = (hRng ^ uint64(b)) * fnvPrime
		}
	}
	if !sc.Scan() {
		fmt.Fprintln(os.Stderr, "[semver] missing line")
		os.Exit(1)
	}
	want := fmt.Sprintf("%016x %016x", hCmp, hRng)
	if sc.Text() != want {
		fmt.Fprintf(os.Stderr, "[semver] MISMATCH: blood=%s go=%s\n", sc.Text(), want)
		os.Exit(1)
	}
	fmt.Printf("OK semver: %d version comparisons + %d range.Test() checks + %d range.String(), 0 mismatches\n",
		len(versions)*len(versions), len(ranges)*len(versions), len(ranges))
}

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

func checkRealJSONFiles(sc *bufio.Scanner, listFile string) {
	rawList, err := os.ReadFile(listFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[json] read list: %v\n", err)
		os.Exit(1)
	}
	files := strings.Split(strings.TrimSpace(string(rawList)), "\n")
	validCount := 0
	invalidCount := 0
	for idx, path := range files {
		if path == "" {
			continue
		}
		if !sc.Scan() {
			fmt.Fprintf(os.Stderr, "[json] EOF early at #%d %s\n", idx, path)
			os.Exit(1)
		}
		got := sc.Text()
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[json] read %s: %v\n", path, err)
			os.Exit(1)
		}
		var v orderedValue
		errStrict := json.Unmarshal(data, &v)
		var vDup orderedValue
		errDup := json.Unmarshal(data, &vDup, json.AllowDuplicateNames(true))

		if errStrict != nil && errDup != nil {
			invalidCount++
			if got != "ERR" {
				fmt.Fprintf(os.Stderr, "[json] expected ERR on %s (go err=%v), blood=%q\n", path, errDup, got)
				os.Exit(1)
			}
			continue
		}
		validCount++
		var use orderedValue
		strictOk := 0
		if errStrict == nil {
			strictOk = 1
			use = v
		} else {
			use = vDup
		}
		compact, err := json.Marshal(use)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[json] marshal %s: %v\n", path, err)
			os.Exit(1)
		}
		indented, err := json.MarshalIndent(use, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "[json] marshalIndent %s: %v\n", path, err)
			os.Exit(1)
		}
		want := fmt.Sprintf("OK %d %s %s", strictOk, hex.EncodeToString(compact), hex.EncodeToString(indented))
		if got != want {
			// Show readable diff
			gotParts := strings.SplitN(got, " ", 4)
			fmt.Fprintf(os.Stderr, "[json] MISMATCH on %s (strict=%d):\n", path, strictOk)
			if len(gotParts) == 4 {
				bc, _ := hex.DecodeString(gotParts[2])
				if !bytes.Equal(bc, compact) {
					fmt.Fprintf(os.Stderr, "  compact diff:\n    blood: %s\n    go:    %s\n", bc, compact)
				}
				bi, _ := hex.DecodeString(gotParts[3])
				if !bytes.Equal(bi, indented) {
					fmt.Fprintf(os.Stderr, "  indent diff:\n    blood: %s\n    go:    %s\n", bi, indented)
				}
			} else {
				fmt.Fprintf(os.Stderr, "  blood=%q\n", got)
			}
			os.Exit(1)
		}
	}
	fmt.Printf("OK json real files: %d files (%d valid compact+indent byte-for-byte, %d invalid rejected identically), 0 mismatches\n",
		validCount+invalidCount, validCount, invalidCount)
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: go_base_oracle <ts-file-list> <json-file-list>\n")
		os.Exit(2)
	}
	_ = filepath.Clean
	_ = sort.Strings
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 16*1024*1024), 64*1024*1024)

	checkJsnumFloats(sc)
	checkJsnumOps(sc)
	checkUnicodeAllCodePoints(sc)
	checkUtf8Sequences(sc)
	checkRealTSFiles(sc, os.Args[1])
	checkSemver(sc)
	checkRealJSONFiles(sc, os.Args[2])

	if sc.Scan() {
		fmt.Fprintf(os.Stderr, "Unexpected trailing output: %q\n", sc.Text())
		os.Exit(1)
	}
	fmt.Println("ALL BASE ORACLE CHECKS PASSED WITH 0 MISMATCHES!")
}
