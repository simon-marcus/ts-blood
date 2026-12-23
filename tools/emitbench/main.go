// Prints every file of ast.pack with Go's printer and without any transformation,
// or runs a transformer (or the script transformer chain) over it first.
//
//	go-emit print ast.pack VARIANT OUT   a pack of what was printed, in the order of the index
//	go-emit bench ast.pack FILTER ROUNDS [VARIANT]   the printer, or the transformers of a variant
//
// VARIANT is one of: plain, no-comments, newlines, jsdoc-style, synthetic, single-line, cloned, erased, stress,
// or `transform:<name>[:key=value...]` for one transformer, or `chain[:key=value...]` for the script transformer
// chain. Options are target=, module=, jsx=, jsxFactory=, jsxFragmentFactory=, jsxImportSource=,
// reactNamespace=, useDefineForClassFields=, experimentalDecorators=, verbatimModuleSyntax=,
// emitDecoratorMetadata=, importHelpers=, isolatedModules=, preserveConstEnums=, rewriteRelativeImportExtensions=.
// `STEP+STEP@OPTION,OPTION` runs some transformers, see transformers.go.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/sourcemap"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/parsetestutil"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/estransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/inliners"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/jsxtransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/moduletransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}

func field(record *[]byte, name string) []byte {
	header, tail, found := bytes.Cut(*record, []byte{'\n'})
	size, ok := strings.CutPrefix(string(header), "@field "+name+" ")
	if !found || !ok {
		panic(name)
	}
	n := number(size)
	*record = tail[n+1:]
	return tail[:n]
}

func put(out *bytes.Buffer, name string, value string) {
	fmt.Fprintf(out, "@field %s %d\n%s\n", name, len(value), value)
}

// A variant: the base printer variant, or transform/chain with compiler options.
type variantSpec struct {
	base      string
	transform string
	options   *core.CompilerOptions
}

func parseBool(s string) core.Tristate {
	switch s {
	case "true", "1":
		return core.TSTrue
	case "false", "0":
		return core.TSFalse
	}
	panic("bad boolean: " + s)
}

func parseTarget(s string) core.ScriptTarget {
	switch strings.ToLower(s) {
	case "es5":
		return core.ScriptTargetES5
	case "es2015":
		return core.ScriptTargetES2015
	case "es2016":
		return core.ScriptTargetES2016
	case "es2017":
		return core.ScriptTargetES2017
	case "es2018":
		return core.ScriptTargetES2018
	case "es2019":
		return core.ScriptTargetES2019
	case "es2020":
		return core.ScriptTargetES2020
	case "es2021":
		return core.ScriptTargetES2021
	case "es2022":
		return core.ScriptTargetES2022
	case "es2023":
		return core.ScriptTargetES2023
	case "es2024":
		return core.ScriptTargetES2024
	case "es2025":
		return core.ScriptTargetES2025
	case "es2026", "latest":
		return core.ScriptTargetES2026
	case "esnext":
		return core.ScriptTargetESNext
	}
	panic("bad target: " + s)
}

func parseModule(s string) core.ModuleKind {
	switch strings.ToLower(s) {
	case "none":
		return core.ModuleKindNone
	case "commonjs", "cjs":
		return core.ModuleKindCommonJS
	case "amd":
		return core.ModuleKindAMD
	case "umd":
		return core.ModuleKindUMD
	case "system":
		return core.ModuleKindSystem
	case "es2015":
		return core.ModuleKindES2015
	case "es2020":
		return core.ModuleKindES2020
	case "es2022":
		return core.ModuleKindES2022
	case "esnext", "esm":
		return core.ModuleKindESNext
	case "node16":
		return core.ModuleKindNode16
	case "node18":
		return core.ModuleKindNode18
	case "node20":
		return core.ModuleKindNode20
	case "nodenext":
		return core.ModuleKindNodeNext
	case "preserve":
		return core.ModuleKindPreserve
	}
	panic("bad module: " + s)
}

func parseJsx(s string) core.JsxEmit {
	switch strings.ToLower(s) {
	case "none":
		return core.JsxEmitNone
	case "preserve":
		return core.JsxEmitPreserve
	case "react":
		return core.JsxEmitReact
	case "react-native":
		return core.JsxEmitReactNative
	case "react-jsx":
		return core.JsxEmitReactJSX
	case "react-jsx-dev":
		return core.JsxEmitReactJSXDev
	}
	panic("bad jsx: " + s)
}

func parseVariant(variant string) variantSpec {
	parts := strings.Split(variant, ":")
	base := parts[0]
	if base != "transform" && base != "chain" {
		return variantSpec{base: base, options: &core.CompilerOptions{}}
	}
	spec := variantSpec{base: base, options: &core.CompilerOptions{}}
	optParts := parts[1:]
	if base == "transform" {
		if len(parts) < 2 {
			panic("transform variant needs a name")
		}
		spec.transform = strings.ReplaceAll(parts[1], "-", "")
		optParts = parts[2:]
	}
	for _, part := range optParts {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			panic("bad variant option: " + part)
		}
		o := spec.options
		switch key {
		case "target":
			o.Target = parseTarget(value)
		case "module":
			o.Module = parseModule(value)
		case "jsx":
			o.Jsx = parseJsx(value)
		case "jsxFactory":
			o.JsxFactory = value
		case "jsxFragmentFactory":
			o.JsxFragmentFactory = value
		case "jsxImportSource":
			o.JsxImportSource = value
		case "reactNamespace":
			o.ReactNamespace = value
		case "useDefineForClassFields":
			o.UseDefineForClassFields = parseBool(value)
		case "experimentalDecorators":
			o.ExperimentalDecorators = parseBool(value)
		case "verbatimModuleSyntax":
			o.VerbatimModuleSyntax = parseBool(value)
		case "emitDecoratorMetadata":
			o.EmitDecoratorMetadata = parseBool(value)
		case "importHelpers":
			o.ImportHelpers = parseBool(value)
		case "isolatedModules":
			o.IsolatedModules = parseBool(value)
		case "preserveConstEnums":
			o.PreserveConstEnums = parseBool(value)
		case "rewriteRelativeImportExtensions":
			o.RewriteRelativeImportExtensions = parseBool(value)
		default:
			panic("unknown variant option: " + key)
		}
	}
	return spec
}

// A fake EmitResolver for emitbench: the reference resolver built on binder data, and isolated entity names made from
// options and pragmas. Any other method of printer.EmitResolver panics (it is not overridden).
type benchEmitResolver struct {
	printer.EmitResolver
	ctx       *printer.EmitContext
	options   *core.CompilerOptions
	resolver  binder.ReferenceResolver
	overrides map[*ast.Node]*ast.Node
}

func (r *benchEmitResolver) EmitContext() *printer.EmitContext { return r.ctx }

func (r *benchEmitResolver) GetReferencedExportContainer(node *ast.IdentifierNode, prefixLocals bool) *ast.Node {
	return r.resolver.GetReferencedExportContainer(node, prefixLocals)
}
func (r *benchEmitResolver) GetReferencedImportDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if x, ok := r.overrides[node.AsNode()]; ok {
		return x
	}
	return r.resolver.GetReferencedImportDeclaration(node)
}
func (r *benchEmitResolver) GetReferencedValueDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if x, ok := r.overrides[node.AsNode()]; ok {
		return x
	}
	return r.resolver.GetReferencedValueDeclaration(node)
}
func (r *benchEmitResolver) GetReferencedValueDeclarations(node *ast.IdentifierNode) []*ast.Declaration {
	return r.resolver.GetReferencedValueDeclarations(node)
}
func (r *benchEmitResolver) GetElementAccessExpressionName(expression *ast.ElementAccessExpression) string {
	return r.resolver.GetElementAccessExpressionName(expression)
}
func (r *benchEmitResolver) GetReferencedMemberValueDeclaration(node *ast.Node) *ast.Declaration {
	return r.resolver.GetReferencedMemberValueDeclaration(node)
}
func (r *benchEmitResolver) SetReferencedImportDeclaration(node *ast.IdentifierNode, ref *ast.Declaration) {
	r.overrides[node.AsNode()] = ref.AsNode()
}

func (r *benchEmitResolver) parseEntityName(name string) *ast.Node {
	if name == "" {
		return nil
	}
	f := r.ctx.Factory
	parts := strings.Split(name, ".")
	result := f.NewIdentifier(parts[0])
	for _, part := range parts[1:] {
		result = f.NewPropertyAccessExpression(result, nil, f.NewIdentifier(part), ast.NodeFlagsNone)
	}
	return result
}

func (r *benchEmitResolver) GetJsxFactoryEntity(location *ast.Node) *ast.Node {
	if location != nil {
		file := ast.GetSourceFileOfNode(location)
		if file != nil {
			if pragma := ast.GetPragmaFromSourceFile(file, "jsx"); pragma != nil {
				if name := pragma.Args["factory"].Value; name != "" {
					return r.parseEntityName(name)
				}
			}
		}
	}
	if r.options.JsxFactory != "" {
		return r.parseEntityName(r.options.JsxFactory)
	}
	ns := r.options.ReactNamespace
	if ns == "" {
		ns = "React"
	}
	return r.parseEntityName(ns + ".createElement")
}

func (r *benchEmitResolver) GetJsxFragmentFactoryEntity(location *ast.Node) *ast.Node {
	if location != nil {
		file := ast.GetSourceFileOfNode(location)
		if file != nil {
			if pragma := ast.GetPragmaFromSourceFile(file, "jsxfrag"); pragma != nil {
				if name := pragma.Args["factory"].Value; name != "" {
					return r.parseEntityName(name)
				}
			}
		}
	}
	if r.options.JsxFragmentFactory != "" {
		return r.parseEntityName(r.options.JsxFragmentFactory)
	}
	return nil
}

func newTransformOptions(ec *printer.EmitContext, o *core.CompilerOptions) *transformers.TransformOptions {
	resolver := binder.NewReferenceResolver(o, binder.ReferenceResolverHooks{})
	return &transformers.TransformOptions{
		Context:                   ec,
		CompilerOptions:           o,
		Resolver:                  resolver,
		EmitResolver:              &benchEmitResolver{ctx: ec, options: o, resolver: resolver, overrides: map[*ast.Node]*ast.Node{}},
		GetEmitModuleFormatOfFile: func(ast.HasFileName) core.ModuleKind { return o.GetEmitModuleKind() },
	}
}

func runTransformer(name string, to *transformers.TransformOptions, file *ast.SourceFile) *ast.SourceFile {
	var tx *transformers.Transformer
	switch name {
	case "erased", "typeeraser":
		tx = tstransforms.NewTypeEraserTransformer(to)
	case "using":
		tx = estransforms.NewUsingDeclarationTransformer(to)
	case "esdecorator":
		tx = estransforms.NewEsDecoratorTransformer(to)
	case "classfields":
		tx = estransforms.NewClassFieldsTransformer(to)
	case "logicalassignment":
		tx = estransforms.NewLogicalAssignmentTransformer(to)
	case "nullishcoalescing":
		tx = estransforms.NewNullishCoalescingTransformer(to)
	case "optionalchain":
		tx = estransforms.NewOptionalChainTransformer(to)
	case "optionalcatch":
		tx = estransforms.NewOptionalCatchTransformer(to)
	case "objectrestspread":
		tx = estransforms.NewObjectRestSpreadTransformer(to)
	case "forawait":
		tx = estransforms.NewForAwaitTransformer(to)
	case "taggedtemplate":
		tx = estransforms.NewTaggedTemplateTransformer(to)
	case "async":
		tx = estransforms.NewAsyncTransformer(to)
	case "exponentiation":
		tx = estransforms.NewExponentiationTransformer(to)
	case "usestrict":
		tx = estransforms.NewUseStrictTransformer(to)
	case "jsx":
		tx = jsxtransforms.NewJSXTransformer(to)
	case "importelision":
		tx = tstransforms.NewImportElisionTransformer(to)
	case "legacydecorators":
		tx = tstransforms.NewLegacyDecoratorsTransformer(to)
	case "runtimesyntax":
		tx = tstransforms.NewRuntimeSyntaxTransformer(to)
	case "constenum":
		tx = inliners.NewConstEnumInliningTransformer(to)
	case "modulecommonjs":
		tx = moduletransforms.NewCommonJSModuleTransformer(to)
	case "modulees":
		tx = moduletransforms.NewESModuleTransformer(to)
	case "moduleimplied":
		tx = moduletransforms.NewImpliedModuleTransformer(to)
	default:
		panic("unknown transform: " + name)
	}
	return tx.TransformSourceFile(file)
}

// The script transformer chain of compiler/emitter.go, as far as the transformers ported here go: the type eraser, JSX
// when enabled for a JSX file, the ES downlevel chain the target gives, and "use strict". Module transforms and the
// checker-dependent passes are added here as they land in Blood.
func runChain(to *transformers.TransformOptions, file *ast.SourceFile) *ast.SourceFile {
	file = tstransforms.NewTypeEraserTransformer(to).TransformSourceFile(file)
	if to.CompilerOptions.GetJSXTransformEnabled() && file.LanguageVariant == core.LanguageVariantJSX {
		file = jsxtransforms.NewJSXTransformer(to).TransformSourceFile(file)
	}
	if tx := estransforms.GetESTransformer(to); tx != nil {
		file = tx.TransformSourceFile(file)
	}
	file = estransforms.NewUseStrictTransformer(to).TransformSourceFile(file)
	return file
}

type job struct {
	key  string
	opts ast.SourceFileParseOptions
	kind core.ScriptKind
	text string
	out  bytes.Buffer
}

func options(variant string) printer.PrinterOptions {
	if strings.HasPrefix(variant, "modules-") {
		return printer.PrinterOptions{NewLine: core.NewLineKindLF}
	}
	switch variant {
	case "plain", "synthetic", "cloned", "erased", "stress":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF}
	case "no-comments":
		return printer.PrinterOptions{NewLine: core.NewLineKindCRLF, RemoveComments: true, InlineSources: true, OmitBraceSourceMapPositions: true}
	case "newlines":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, PreserveSourceNewlines: true, NeverAsciiEscape: true, OmitTrailingSemicolon: true, Target: core.ScriptTargetES2021}
	case "jsdoc-style":
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, OnlyPrintJSDocStyle: true, TerminateUnterminatedLiterals: true}
	case "single-line":
		return printer.PrinterOptions{RemoveComments: true, OmitTrailingSemicolon: true, NeverAsciiEscape: true}
	}
	if isTransformation(variant) {
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, Target: compilerOptions(variant).Target}
	}
	panic("unknown variant")
}

func specPrinterOptions(spec variantSpec) printer.PrinterOptions {
	if spec.base == "transform" || spec.base == "chain" {
		return printer.PrinterOptions{NewLine: core.NewLineKindLF, Target: spec.options.Target}
	}
	return options(spec.base)
}

func (j *job) print(variant string) {
	defer func() {
		if e := recover(); e != nil {
			j.out.Reset()
			put(&j.out, "panic", fmt.Sprint(e))
		}
	}()
	spec := parseVariant(variant)
	file := parser.ParseSourceFile(j.opts, j.text, j.kind)
	ec := printer.NewEmitContext()
	if strings.HasPrefix(variant, "modules-chain-") || variant == "modules-values" || variant == "modules-elision" || variant == "modules-inline" {
		file = j.checked(ec, file, variant)
	} else if strings.HasPrefix(variant, "modules-") {
		file = moduleFile(ec, file, variant)
	} else if isTransformation(variant) {
		binder.BindSourceFile(file)
		file = transformFile(ec, file, variant)
	}
	switch spec.base {
	case "cloned":
		var v *ast.NodeVisitor
		v = ec.NewNodeVisitor(func(n *ast.Node) *ast.Node {
			updated := v.VisitEachChild(n)
			if updated == n {
				updated = n.Clone(ec.Factory)
			}
			return updated
		})
		file = v.VisitSourceFile(file)
	case "erased":
		file = tstransforms.NewTypeEraserTransformer(&transformers.TransformOptions{CompilerOptions: &core.CompilerOptions{}, Context: ec}).TransformSourceFile(file)
	case "stress":
		file = stressFile(ec, file)
	case "transform":
		binder.BindSourceFile(file)
		to := newTransformOptions(ec, spec.options)
		file = runTransformer(spec.transform, to, file)
	case "chain":
		binder.BindSourceFile(file)
		to := newTransformOptions(ec, spec.options)
		file = runChain(to, file)
	}
	p := printer.NewPrinter(specPrinterOptions(spec), printer.PrintHandlers{}, ec)
	switch spec.base {
	case "synthetic":
		parsetestutil.MarkSyntheticRecursive(file.AsNode())
		put(&j.out, "text", p.EmitSourceFile(file))
	case "single-line":
		var lines strings.Builder
		for _, n := range file.Statements.Nodes {
			w, done := printer.GetSingleLineStringWriter()
			p.Write(n, file, w, nil)
			lines.WriteString(w.String())
			lines.WriteString("\n")
			done()
		}
		put(&j.out, "text", lines.String())
	default:
		w := printer.NewTextWriter(p.Options.NewLine.GetNewLineCharacter(), 0)
		g := sourcemap.NewGenerator("out.js", "", "/", tspath.CaseSensitive)
		p.Write(file.AsNode(), file, w, g)
		put(&j.out, "text", w.String())
		put(&j.out, "map", g.String())
	}
}

func main() {
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	field(&data, "stage")
	index := string(field(&data, "index"))
	kinds := map[string]core.ScriptKind{}
	for _, k := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX, core.ScriptKindJSON} {
		kinds[k.String()] = k
	}
	var jobs []*job
	for line := range strings.SplitSeq(index, "\n") {
		if !strings.HasPrefix(line, "file ") {
			continue
		}
		parts := strings.Split(line, "\t")
		off := number(parts[1])
		record := data[off : off+number(parts[2])]
		j := &job{key: parts[0]}
		field(&record, "path")
		if err := json.Unmarshal(field(&record, "parseOptions"), &j.opts); err != nil {
			panic(err)
		}
		kind, ok := kinds[string(field(&record, "scriptKind"))]
		if !ok {
			panic("unknown script kind")
		}
		j.kind = kind
		j.text = string(field(&record, "text"))
		jobs = append(jobs, j)
	}
	if os.Args[1] == "bench" {
		if len(os.Args) > 5 {
			benchTransformers(jobs, os.Args[3], number(os.Args[4]), os.Args[5])
			return
		}
		bench(jobs, os.Args[3], number(os.Args[4]))
		return
	}
	var wg sync.WaitGroup
	next := make(chan *job)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for j := range next {
				j.print(os.Args[3])
			}
		})
	}
	for _, j := range jobs {
		next <- j
	}
	close(next)
	wg.Wait()
	f, err := os.Create(os.Args[4])
	if err != nil {
		panic(err)
	}
	var table, body bytes.Buffer
	for _, j := range jobs {
		fmt.Fprintf(&table, "%s\t%d\t%d\n", j.key, body.Len(), j.out.Len())
		body.Write(j.out.Bytes())
	}
	var head bytes.Buffer
	put(&head, "stage", "emit")
	put(&head, "index", table.String())
	f.Write(head.Bytes())
	f.Write(body.Bytes())
	if err := f.Close(); err != nil {
		panic(err)
	}
}

// Time of the printer only, on files parsed before. Files with a panic are left out, as in Blood.
func bench(jobs []*job, filter string, rounds int) {
	runtime.GOMAXPROCS(1)
	debug.SetGCPercent(100)
	var files []*ast.SourceFile
	size := 0
	for _, j := range jobs {
		if !strings.Contains(string(j.opts.FileName), filter) {
			continue
		}
		j.print("plain")
		if bytes.HasPrefix(j.out.Bytes(), []byte("@field panic")) {
			continue
		}
		size += len(j.text)
		files = append(files, parser.ParseSourceFile(j.opts, j.text, j.kind))
	}
	for _, maps := range []bool{false, true} {
		for range rounds {
			runtime.GC()
			start := time.Now()
			written := 0
			w := printer.NewTextWriter("\n", 0)
			p := printer.NewPrinter(options("plain"), printer.PrintHandlers{}, nil)
			for _, f := range files {
				var g *sourcemap.Generator
				if maps {
					g = sourcemap.NewGenerator("out.js", "", "/", tspath.CaseSensitive)
				}
				p.Write(f.AsNode(), f, w, g)
				written += len(w.String())
				if maps {
					written += len(g.String())
				}
			}
			dt := time.Since(start)
			fmt.Printf("files=%d maps=%v in=%d out=%d ns=%d MB/s=%.1f\n", len(files), maps, size, written, dt.Nanoseconds(), float64(size)/dt.Seconds()/1e6)
		}
	}
}
