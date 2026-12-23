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
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
)

// Transformers by the names of a variant. Those that Go doesn't export come from export.go.
var steps = map[string]transformers.TransformerFactory{
	"erase":            tstransforms.NewTypeEraserTransformer,
	"runtime":          tstransforms.NewRuntimeSyntaxTransformer,
	"legacy-decorator": tstransforms.NewLegacyDecoratorsTransformer,
	"use-strict":       estransforms.NewUseStrictTransformer,
	"es-decorator":     estransforms.NewEsDecoratorTransformer,
	"class-fields":     estransforms.NewClassFieldsTransformer,
	"jsx":              jsxtransforms.NewJSXTransformer,
	"es":               estransforms.GetESTransformer,
}

var targets = map[string]core.ScriptTarget{
	"es2015": core.ScriptTargetES2015, "es2016": core.ScriptTargetES2016, "es2017": core.ScriptTargetES2017, "es2018": core.ScriptTargetES2018,
	"es2019": core.ScriptTargetES2019, "es2020": core.ScriptTargetES2020, "es2021": core.ScriptTargetES2021, "es2022": core.ScriptTargetES2022,
	"es2026": core.ScriptTargetES2026, "esnext": core.ScriptTargetESNext,
}

// Knows no value of any enum member. Any other question about types panics, but the resolver of JSX answers with the
// frozen reference resolver and the option names like the transformer tests.
type noValues struct {
	printer.EmitResolver
	ctx       *printer.EmitContext
	options   *core.CompilerOptions
	resolver  binder.ReferenceResolver
	overrides map[*ast.Node]*ast.Node
}

func (r *noValues) GetEnumMemberValue(*ast.Node) (result evaluator.Result) { return }
func (r *noValues) EmitContext() *printer.EmitContext { return r.ctx }
func (r *noValues) GetReferencedExportContainer(node *ast.IdentifierNode, prefixLocals bool) *ast.Node {
	if r.resolver == nil {
		return nil
	}
	return r.resolver.GetReferencedExportContainer(node, prefixLocals)
}
func (r *noValues) SetReferencedImportDeclaration(node *ast.IdentifierNode, ref *ast.Declaration) {
	if r.overrides == nil {
		r.overrides = map[*ast.Node]*ast.Node{}
	}
	r.overrides[node.AsNode()] = ref.AsNode()
}
func (r *noValues) GetReferencedImportDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if x, ok := r.overrides[node.AsNode()]; ok {
		return x
	}
	if r.resolver != nil {
		return r.resolver.GetReferencedImportDeclaration(node)
	}
	return nil
}
func (r *noValues) GetReferencedValueDeclaration(node *ast.IdentifierNode) *ast.Declaration {
	if x, ok := r.overrides[node.AsNode()]; ok {
		return x
	}
	if r.resolver != nil {
		return r.resolver.GetReferencedValueDeclaration(node)
	}
	return nil
}
func parseTransformerEntityName(f *printer.NodeFactory, name string) *ast.Node {
	if name == "" {
		return nil
	}
	parts := strings.Split(name, ".")
	result := f.NewIdentifier(parts[0])
	for _, part := range parts[1:] {
		result = f.NewQualifiedName(result, f.NewIdentifier(part))
	}
	return result
}
func (r *noValues) GetJsxFactoryEntity(location *ast.Node) *ast.Node {
	if location != nil {
		if file := ast.GetSourceFileOfNode(location); file != nil {
			if pragma := ast.GetPragmaFromSourceFile(file, "jsx"); pragma != nil {
				if name := pragma.Args["factory"].Value; name != "" {
					return parseTransformerEntityName(r.ctx.Factory, name)
				}
			}
		}
	}
	if r.options != nil && r.options.JsxFactory != "" {
		return parseTransformerEntityName(r.ctx.Factory, r.options.JsxFactory)
	}
	ns := "React"
	if r.options != nil && r.options.ReactNamespace != "" {
		ns = r.options.ReactNamespace
	}
	return parseTransformerEntityName(r.ctx.Factory, ns+".createElement")
}
func (r *noValues) GetJsxFragmentFactoryEntity(location *ast.Node) *ast.Node {
	if location != nil {
		if file := ast.GetSourceFileOfNode(location); file != nil {
			if pragma := ast.GetPragmaFromSourceFile(file, "jsxfrag"); pragma != nil {
				if name := pragma.Args["factory"].Value; name != "" {
					return parseTransformerEntityName(r.ctx.Factory, name)
				}
			}
		}
	}
	if r.options != nil && r.options.JsxFragmentFactory != "" {
		return parseTransformerEntityName(r.ctx.Factory, r.options.JsxFragmentFactory)
	}
	return nil
}

// STEP+STEP@OPTION,OPTION
func isTransformation(variant string) bool { return strings.Contains(variant, "@") }

func compilerOptions(variant string) *core.CompilerOptions {
	o := &core.CompilerOptions{Target: core.ScriptTargetES2026, Module: core.ModuleKindESNext, UseDefineForClassFields: core.TSTrue}
	_, names, _ := strings.Cut(variant, "@")
	for name := range strings.SplitSeq(names, ",") {
		switch name {
		case "set":
			o.UseDefineForClassFields = core.TSFalse
		case "legacy":
			o.ExperimentalDecorators = core.TSTrue
		case "commonjs":
			o.Module = core.ModuleKindCommonJS
		case "preserve":
			o.Module = core.ModuleKindPreserve
		default:
			if key, val, ok := strings.Cut(name, "="); ok {
				switch key {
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
	return o
}

func transformers_(ec *printer.EmitContext, variant string) []*transformers.Transformer {
	options := compilerOptions(variant)
	referenceResolver := binder.NewReferenceResolver(options, binder.ReferenceResolverHooks{})
	opts := &transformers.TransformOptions{
		CompilerOptions: options, Context: ec,
		EmitResolver: &noValues{ctx: ec, options: options, resolver: referenceResolver},
		Resolver:     referenceResolver,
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
