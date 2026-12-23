package main

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/evaluator"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/estransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/jsxtransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/moduletransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// Transformers by the names of a variant. Those that Go doesn't export come from export.go.
var steps = map[string]transformers.TransformerFactory{
	"erase":              tstransforms.NewTypeEraserTransformer,
	"runtime":            tstransforms.NewRuntimeSyntaxTransformer,
	"legacy-decorator":   tstransforms.NewLegacyDecoratorsTransformer,
	"use-strict":         estransforms.NewUseStrictTransformer,
	"es-decorator":       estransforms.NewEsDecoratorTransformer,
	"class-fields":       estransforms.NewClassFieldsTransformer,
	"using":              estransforms.NewUsingDeclarationTransformer,
	"logical-assignment": estransforms.NewLogicalAssignmentTransformer,
	"nullish-coalescing": estransforms.NewNullishCoalescingTransformer,
	"optional-chain":     estransforms.NewOptionalChainTransformer,
	"optional-catch":     estransforms.NewOptionalCatchTransformer,
	"object-rest-spread": estransforms.NewObjectRestSpreadTransformer,
	"for-await":          estransforms.NewForAwaitTransformer,
	"tagged-template":    estransforms.NewTaggedTemplateTransformer,
	"async":              estransforms.NewAsyncTransformer,
	"exponentiation":     estransforms.NewExponentiationTransformer,
	"jsx":                jsxtransforms.NewJSXTransformer,
	"es":                 estransforms.GetESTransformer,
	"module":             moduleTransformer,
}

var targets = map[string]core.ScriptTarget{
	"es5": core.ScriptTargetES5, "es2015": core.ScriptTargetES2015, "es2016": core.ScriptTargetES2016, "es2017": core.ScriptTargetES2017,
	"es2018": core.ScriptTargetES2018, "es2019": core.ScriptTargetES2019, "es2020": core.ScriptTargetES2020, "es2021": core.ScriptTargetES2021,
	"es2022": core.ScriptTargetES2022, "es2023": core.ScriptTargetES2023, "es2024": core.ScriptTargetES2024, "es2025": core.ScriptTargetES2025,
	"es2026": core.ScriptTargetES2026, "esnext": core.ScriptTargetESNext,
}

// Go: getModuleTransformer of compiler/emitter.go.
func moduleTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	switch opts.CompilerOptions.GetEmitModuleKind() {
	case core.ModuleKindPreserve:
		return moduletransforms.NewESModuleTransformer(opts)
	case core.ModuleKindNone, core.ModuleKindAMD, core.ModuleKindUMD, core.ModuleKindSystem:
		return moduletransforms.NewCommonJSModuleTransformer(opts)
	}
	return moduletransforms.NewImpliedModuleTransformer(opts)
}

// What EmitResolver answers about names without a checker: what the binder knows, and nothing about nodes that a
// transformer made but for the imports of JSX.
type names struct {
	resolver binder.ReferenceResolver
	imports  map[*ast.Node]*ast.Node
}

func newNames(options *core.CompilerOptions) names {
	return names{binder.NewReferenceResolver(options, binder.ReferenceResolverHooks{}), map[*ast.Node]*ast.Node{}}
}
func (r *names) GetReferencedExportContainer(node *ast.IdentifierNode, prefixLocals bool) *ast.Node {
	if !ast.IsParseTreeNode(node) {
		return nil
	}
	return r.resolver.GetReferencedExportContainer(node, prefixLocals)
}
func (r *names) SetReferencedImportDeclaration(node *ast.IdentifierNode, ref *ast.Declaration) {
	r.imports[node] = ref
}
func (r *names) GetReferencedImportDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if !ast.IsParseTreeNode(node) {
		return r.imports[node]
	}
	return r.resolver.GetReferencedImportDeclaration(node)
}
func (r *names) GetReferencedValueDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if !ast.IsParseTreeNode(node) {
		return nil
	}
	return r.resolver.GetReferencedValueDeclaration(node)
}
func (r *names) GetReferencedValueDeclarations(node *ast.IdentifierNode) []*ast.Declaration {
	if !ast.IsParseTreeNode(node) {
		return nil
	}
	return r.resolver.GetReferencedValueDeclarations(node)
}
func (r *names) GetElementAccessExpressionName(expression *ast.ElementAccessExpression) string {
	return r.resolver.GetElementAccessExpressionName(expression)
}
func (r *names) GetReferencedMemberValueDeclaration(node *ast.Node) *ast.Declaration {
	return r.resolver.GetReferencedMemberValueDeclaration(node)
}

// Knows no value of any enum member, and the factories of JSX from pragmas and options. Any other question panics.
type unchecked struct{ printer.EmitResolver } // one level below names, whose methods win
type noValues struct {
	unchecked
	names
	ctx     *printer.EmitContext
	options *core.CompilerOptions
}

func (r *noValues) GetEnumMemberValue(*ast.Node) (result evaluator.Result) { return }
func (r *noValues) EmitContext() *printer.EmitContext                      { return r.ctx }
func (r *noValues) entityName(file *ast.SourceFile, pragma string, option string) *ast.Node {
	name := option
	if p := ast.GetPragmaFromSourceFile(file, pragma); p != nil && p.Args["factory"].Value != "" {
		name = p.Args["factory"].Value
	}
	if name == "" {
		return nil
	}
	f := r.ctx.Factory
	parts := strings.Split(name, ".")
	result := f.NewIdentifier(parts[0])
	for _, part := range parts[1:] {
		result = f.NewQualifiedName(result, f.NewIdentifier(part))
	}
	return result
}
func (r *noValues) GetJsxFactoryEntity(file *ast.Node) *ast.Node {
	name := r.options.JsxFactory
	if name == "" {
		name = core.OrElse(r.options.ReactNamespace, "React") + ".createElement"
	}
	return r.entityName(file.AsSourceFile(), "jsx", name)
}
func (r *noValues) GetJsxFragmentFactoryEntity(file *ast.Node) *ast.Node {
	return r.entityName(file.AsSourceFile(), "jsxfrag", r.options.JsxFragmentFactory)
}

// STEP+STEP@OPTION,OPTION
func isTransformation(variant string) bool { return strings.Contains(variant, "@") }

func compilerOptions(variant string) *core.CompilerOptions {
	o := &core.CompilerOptions{Target: core.ScriptTargetES2026, Module: core.ModuleKindESNext, UseDefineForClassFields: core.TSTrue}
	setOptions(o, variant)
	return o
}

// The options after the @ of a variant.
func setOptions(o *core.CompilerOptions, variant string) {
	_, names, _ := strings.Cut(variant, "@")
	if names == "" {
		return
	}
	for name := range strings.SplitSeq(names, ",") {
		switch name {
		case "set":
			o.UseDefineForClassFields = core.TSFalse
		case "legacy":
			o.ExperimentalDecorators = core.TSTrue
		case "metadata":
			o.EmitDecoratorMetadata = core.TSTrue
		case "helpers":
			o.ImportHelpers = core.TSTrue
		case "isolated":
			o.IsolatedModules = core.TSTrue
		case "verbatim":
			o.VerbatimModuleSyntax = core.TSTrue
		case "commonjs":
			o.Module = core.ModuleKindCommonJS
		case "preserve":
			o.Module = core.ModuleKindPreserve
		default:
			if key, val, ok := strings.Cut(name, "="); ok {
				switch key {
				case "module":
					o.Module = parseModule(val)
				case "jsx":
					o.Jsx = parseJsx(val)
				case "jsxFactory":
					o.JsxFactory = val
				case "jsxFragmentFactory":
					o.JsxFragmentFactory = val
				case "jsxImportSource":
					o.JsxImportSource = val
				case "reactNamespace":
					o.ReactNamespace = val
				default:
					panic("unknown option " + name)
				}
				continue
			}
			target, ok := targets[name]
			if !ok {
				panic("unknown option " + name)
			}
			o.Target = target
		}
	}
}

func transformers_(ec *printer.EmitContext, variant string) []*transformers.Transformer {
	options := compilerOptions(variant)
	resolver := &noValues{names: newNames(options), ctx: ec, options: options}
	opts := &transformers.TransformOptions{
		CompilerOptions: options, Context: ec,
		EmitResolver:    resolver,
		Resolver:        resolver,
		CaseSensitivity: tspath.CaseSensitive,
		GetEmitModuleFormatOfFile: func(file ast.HasFileName) core.ModuleKind {
			return ast.GetEmitModuleFormatOfFileWorker(file.FileName(), options, ast.SourceFileMetaData{})
		},
	}
	names, _, _ := strings.Cut(variant, "@")
	var result []*transformers.Transformer
	for name := range strings.SplitSeq(names, "+") {
		step, ok := steps[name]
		if !ok {
			panic("unknown transformer " + name)
		}
		if tx := step(opts); tx != nil {
			result = append(result, tx)
		}
	}
	return result
}

func transformFile(ec *printer.EmitContext, file *ast.SourceFile, variant string) *ast.SourceFile {
	for _, tx := range transformers_(ec, variant) {
		file = tx.TransformSourceFile(file)
	}
	return file
}

// Time of the transformers only, on one thread and on files parsed and bound before, with a context for each file.
func benchTransformers(jobs []*job, filter string, rounds int, variant string) {
	runtime.GOMAXPROCS(1)
	debug.SetGCPercent(100)
	var files []*ast.SourceFile
	size := 0
	for _, j := range jobs {
		if !strings.Contains(string(j.opts.FileName), filter) {
			continue
		}
		j.print(variant)
		if bytes.HasPrefix(j.out.Bytes(), []byte("@field panic")) {
			continue
		}
		size += len(j.text)
		file := parser.ParseSourceFile(j.opts, j.text, j.kind)
		binder.BindSourceFile(file)
		file.SubtreeFacts()
		files = append(files, file)
	}
	for range rounds {
		runtime.GC()
		changed := 0
		start := time.Now()
		for _, f := range files {
			if transformFile(printer.NewEmitContext(), f, variant) != f {
				changed++
			}
		}
		dt := time.Since(start)
		fmt.Printf("files=%d changed=%d in=%d ns=%d MB/s=%.1f\n", len(files), changed, size, dt.Nanoseconds(), float64(size)/dt.Seconds()/1e6)
	}
}
