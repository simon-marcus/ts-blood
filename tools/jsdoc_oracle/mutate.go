package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

var pieces = strings.Split("*|**|/|{|}|[|]|(|)|<|>|`|```|@|=|.|...|,|:|?|!|#|-|\\|\"|'| |  |\t|\n|\n * |\n   * |\n * @|\r\n|\u00a0|\ufeff|\u200b|\u0085|\u00e9|\\u0061|"+
	"@param|@param {string} a |@param {Object} o\n * @param {number} o.x \n * @param {string} [o.y=1] z\n |@param {Object[]} o\n * @param o.p.q |"+
	"@returns {number} |@return|@type {string} |@type {(a: string) => T}|@type {function(this: A, ...string=): B}|@typedef {Object} T1\n * @property {string} [p] q\n |"+
	"@typedef {{a: 1}} A.B.C\n|@typedef N.T\n * @type {string}\n|@callback cb\n * @param {number} a\n * @returns {string} r\n|@callback X.y |@template T, U |@template {string} [T=1] |@template const T |"+
	"@overload\n * @param {number} x\n * @returns {T}\n|@satisfies {T} |@import {a} from \"b\"\n|@import d, * as n from 'm' with {type: 'x'}|@implements {I<T>} |@extends {B<T>} |@augments A.B |"+
	"@this {T} |@readonly|@private |@public|@protected|@override |@deprecated x|@see {@link A.b#c} |@see http://x |@see foo.bar |{@link a b}|{@linkcode a#b|c}|{@linkplain https://a}|"+
	"@throws {E} |@exception|@unknown x|@prop {number} x |@property {Object} a\n * @property {number} a.b |@class|@enum {number}|*/ /** |=>|function(string)|this|class|import(\"x\")|typeof x|string|T[]", "|")

// Changes that are likely to matter: within a comment, and at its borders.
func mutated(entries []entry, count int, seed uint64) []entry {
	r := rand.New(rand.NewPCG(seed, 0))
	var usable []input
	for _, e := range entries {
		in := read(e.data)
		if in.kind != core.ScriptKindJSON && len(in.text) < 20000 && strings.Contains(in.text, "/**") {
			usable = append(usable, in)
		}
	}
	var result []entry
	for i := range count {
		in := usable[r.IntN(len(usable))]
		if r.IntN(2) == 0 {
			// The same text as JavaScript.
			in.kind = core.ScriptKindJS
			in.opts.FileName = "/.src/a.js"
			in.opts.PathKey = "/.src/a.js"
		}
		for range 1 + r.IntN(6) {
			in.text = mutate(r, in.text)
		}
		var b bytes.Buffer
		field(&b, "path", in.opts.FileName.AsString())
		opts, err := json.Marshal(in.opts, json.Deterministic(true))
		must(err)
		field(&b, "parseOptions", string(opts))
		field(&b, "scriptKind", in.kind.String())
		field(&b, "text", in.text)
		result = append(result, entry{fmt.Sprintf("file %06d", i), b.Bytes()})
	}
	return result
}

func mutate(r *rand.Rand, text string) string {
	comments := strings.Count(text, "/**")
	if comments == 0 {
		return text
	}
	start := 0
	for range 1 + r.IntN(comments) {
		start += strings.Index(text[start:], "/**") + 3
	}
	end := len(text)
	if n := strings.Index(text[start:], "*/"); n >= 0 {
		end = start + n + 2
	}
	at := start + r.IntN(end-start+1)
	piece := pieces[r.IntN(len(pieces))]
	switch r.IntN(8) {
	case 0: // delete a few bytes, perhaps not at the border of a rune
		return text[:at] + text[min(len(text), at+1+r.IntN(4)):]
	case 1: // delete a stretch
		return text[:at] + text[at+r.IntN(end-at+1):]
	case 2: // repeat a stretch
		to := at + r.IntN(end-at+1)
		return text[:to] + text[at:to] + text[to:]
	case 3: // a new comment before any line
		line := strings.LastIndexByte(text[:r.IntN(len(text)+1)], '\n') + 1
		return text[:line] + "/** " + piece + pieces[r.IntN(len(pieces))] + " */" + text[line:]
	default:
		return text[:at] + piece + text[at:]
	}
}

// Go: dump in tools/oracle/dump.go, with the fields that jsdoc_compare reads.
func writeChanged(entries []entry, path string) {
	complete := make([][]byte, len(entries))
	parallel(len(entries), func(i int) {
		in := read(entries[i].data)
		f := parser.ParseSourceFile(in.opts, in.text, in.kind)
		b := bytes.NewBuffer(bytes.Clone(entries[i].data))
		w := walker{f: f, out: b, plain: true}
		w.visit(f.AsNode())
		diagnostics := func(name string, list []*ast.Diagnostic) {
			for _, d := range list {
				field(b, name, fmt.Sprintf("%d %d %d 0\n%s", d.Code(), d.Pos(), d.Len(), d.String()))
			}
		}
		diagnostics("diagnostic", f.Diagnostics())
		diagnostics("jsDiagnostic", f.JSDiagnostics())
		diagnostics("jsdocDiagnostic", f.JSDocDiagnostics())
		complete[i] = b.Bytes()
	})
	var index, body bytes.Buffer
	for i, e := range entries {
		fmt.Fprintf(&index, "%s\t%d\t%d\n", e.key, body.Len(), len(complete[i]))
		body.Write(complete[i])
	}
	var out bytes.Buffer
	field(&out, "stage", "ast")
	field(&out, "index", index.String())
	out.Write(body.Bytes())
	must(os.WriteFile(path, out.Bytes(), 0o644))
}
