package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/stringutil"
)

func flag(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

func checkUnicode() {
	run("unicode", nil, func(o *output) {
		for r := rune(0); r <= unicode.MaxRune; r++ {
			ctx := func() string { return fmt.Sprintf("%U", r) }
			check := func(name string, want bool) { compare(name, o.word(), flag(want), ctx) }
			check("identifier-start", stringutil.IsUnicodeIdentifierStart(r))
			check("identifier-part", stringutil.IsUnicodeIdentifierPart(r))
			check("whitespace", stringutil.IsWhiteSpaceLike(r))
			check("single-line-space", stringutil.IsWhiteSpaceSingleLine(r))
			check("line-break", stringutil.IsLineBreak(r))
			compare("unicode-lower", o.word(), uint64(unicode.ToLower(r)), ctx)
			s := stringutil.EncodeJSStringRune(r)
			compare("js-encode", o.str(), s, ctx)
			compare("js-lower", o.str(), stringutil.ToLowerJS(s), ctx)
			compare("js-upper", o.str(), stringutil.ToUpperJS(s), ctx)
			// The single-rune test cannot exercise the conditional final sigma.
			compare("sigma-before", o.str(), stringutil.ToLowerJS(s+"Σ"), ctx)
			compare("sigma-after", o.str(), stringutil.ToLowerJS("AΣ"+s+"A"), ctx)
		}
	})
}

func checkLines(o *output, s string, ctx func() string) {
	compare("utf16", o.word(), uint64(core.UTF16Len(s)), ctx)
	starts := core.ComputeECMALineStarts(s)
	n := o.word()
	compare("line-count", n, uint64(len(starts)), ctx)
	count := uint64(len(starts))
	for i := range max(n, count) {
		got, want := int64(-1), int64(-1)
		if i < n {
			got = int64(o.word())
		}
		if i < count {
			want = int64(starts[i])
		}
		compare("line-offset", got, want, func() string { return fmt.Sprintf("%s line=%d", ctx(), i) })
	}
}

func checkBytes() {
	var data corpus
	for _, s := range []string{"", "\r\n\r\n\n\r", "\xef\xbb\xbf\u2028\u2029", "İΣͅß", "\xed\xa0\x80\xed\xb0\x80", "\xf0\x90\x80", "\xf4\x90\x80\x80"} {
		data.str(s)
	}
	for i := range 65_536 {
		data.str(string([]byte{byte(i >> 8), byte(i)}))
	}
	var state uint64 = 0xabcdef0123456789
	for range 100_000 {
		n := int(splitmix64(&state)&7) + 1
		v := splitmix64(&state)
		var b [8]byte
		for k := range n {
			b[k] = byte(v >> (8 * k))
		}
		data.str(string(b[:n]))
	}
	for i := range 65 {
		for _, br := range []string{"\r", "\r\n", "\n", "\u2028", "\u2029", "\xe2\x80", "😀", "\xff"} {
			data.str(strings.Repeat("a", i) + br + strings.Repeat("z", 64-i) + br)
		}
	}
	run("bytes", data, func(o *output) {
		for len(data) > 0 {
			s := data.take()
			ctx := func() string { return fmt.Sprintf("%q", s) }
			// Independent forward/backward reference at every byte boundary, including empty slices.
			for i := 0; i <= len(s); i++ {
				r, n := utf8.DecodeRuneInString(s[i:])
				last, m := utf8.DecodeLastRuneInString(s[:i])
				js, w := stringutil.DecodeJSStringRune(s[i:])
				for j, want := range []int{int(r), n, int(last), m, int(js), w} {
					compare([]string{"decode", "decode-width", "last", "last-width", "js-decode", "js-width"}[j], o.word(), uint64(want), func() string { return fmt.Sprintf("%q offset=%d", s, i) })
				}
			}
			checkLines(o, s, ctx)
			compare("combine-surrogates", o.str(), stringutil.CombineSurrogatePairs(s), ctx)
			compare("bytes-lower", o.str(), stringutil.ToLowerJS(s), ctx)
			compare("bytes-upper", o.str(), stringutil.ToUpperJS(s), ctx)
			quoted, err := json.Marshal(s)
			must(err)
			compare("json/quote", o.str(), string(quoted), ctx)
		}
	})
}

func realFiles() (ts, docs []string) {
	const root = ".ref/typescript"
	must(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".json":
			docs = append(docs, path)
		case ".ts", ".tsx", ".cts", ".mts":
			if strings.HasPrefix(path, root+"/tsc/testdata/") {
				ts = append(ts, path)
			}
		}
		return nil
	}))
	if len(ts) == 0 || len(docs) == 0 {
		panic("empty TypeScript or JSON corpus")
	}
	fmt.Printf("real files: %d TypeScript, %d JSON\n", len(ts), len(docs))
	return
}

func checkFiles(paths []string) {
	var data corpus
	for _, p := range paths {
		data.str(p)
	}
	run("files", data, func(o *output) {
		for _, p := range paths {
			b, err := os.ReadFile(p)
			must(err)
			checkLines(o, string(b), func() string { return p })
		}
	})
}
