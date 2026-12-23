package main

import (
	"context"
	"encoding/binary"
	"math"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/evaluator"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/estransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/inliners"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/jsxtransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/moduletransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

// Record scalar checker answers, never emitted nodes. Every query must be made
// in the same order, for the same source range, on the Blood side.
type answers struct {
	printer.EmitResolver
	calls []byte
}

func (r *answers) query(op byte, n *ast.Node) {
	r.calls = append(r.calls, op)
	start, end := -1, -1
	if n != nil {
		start, end = n.Pos(), n.End()
	}
	r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(start))
	r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(end))
}
func (r *answers) flag(b bool) bool {
	if b {
		r.calls = append(r.calls, 1)
	} else {
		r.calls = append(r.calls, 0)
	}
	return b
}
func (r *answers) literal(v any) {
	switch x := v.(type) {
	case nil:
		r.calls = append(r.calls, 0)
	case jsnum.Number:
		r.calls = binary.LittleEndian.AppendUint64(append(r.calls, 1), math.Float64bits(float64(x)))
	case string:
		r.calls = binary.LittleEndian.AppendUint32(append(r.calls, 2), uint32(len(x)))
		r.calls = append(r.calls, x...)
	case jsnum.PseudoBigInt:
		r.calls = append(r.calls, 3)
		r.flag(x.Negative)
		r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(len(x.Base10Value)))
		r.calls = append(r.calls, x.Base10Value...)
	default:
		panic("unexpected constant kind")
	}
}
func (r *answers) MarkLinkedReferencesRecursively(f *ast.SourceFile) {
	r.query(1, f.AsNode())
	r.EmitResolver.MarkLinkedReferencesRecursively(f)
}
func (r *answers) IsReferencedAliasDeclaration(n *ast.Node) bool {
	r.query(2, n)
	return r.flag(r.EmitResolver.IsReferencedAliasDeclaration(n))
}
func (r *answers) IsValueAliasDeclaration(n *ast.Node) bool {
	r.query(3, n)
	return r.flag(r.EmitResolver.IsValueAliasDeclaration(n))
}
func (r *answers) IsTopLevelValueImportEqualsWithEntityName(n *ast.Node) bool {
	r.query(4, n)
	return r.flag(r.EmitResolver.IsTopLevelValueImportEqualsWithEntityName(n))
}
func (r *answers) GetTypeReferenceSerializationKind(n, scope *ast.Node) printer.TypeReferenceSerializationKind {
	r.query(5, n)
	r.query(6, scope)
	v := r.EmitResolver.GetTypeReferenceSerializationKind(n, scope)
	r.calls = append(r.calls, byte(v))
	return v
}
func (r *answers) GetEnumMemberValue(n *ast.Node) evaluator.Result {
	r.query(7, n)
	v := r.EmitResolver.GetEnumMemberValue(n)
	r.literal(v.Value)
	r.flag(v.IsSyntacticallyString)
	return v
}
func (r *answers) GetConstantValue(n *ast.Node) any {
	r.query(8, n)
	v := r.EmitResolver.GetConstantValue(n)
	r.literal(v)
	return v
}

func (r *answers) entity(n *ast.Node) {
	text := ""
	if n != nil {
		text = ast.EntityNameToString(n, (*ast.Node).Text)
	}
	r.literal(text)
}

// Names as the binder knows them, all other answers from the checker.
type checked struct{ printer.EmitResolver }
type namedAnswers struct {
	checked
	names
}

func wholeChain(opt *transformers.TransformOptions, file *ast.SourceFile) *ast.SourceFile {
	o := opt.CompilerOptions
	run := func(on bool, step transformers.TransformerFactory) {
		if on {
			if tx := step(opt); tx != nil {
				file = tx.TransformSourceFile(file)
			}
		}
	}
	run(o.EmitDecoratorMetadata.IsTrue(), tstransforms.NewMetadataTransformer)
	run(true, tstransforms.NewTypeEraserTransformer)
	run(!o.VerbatimModuleSyntax.IsTrue() && !ast.IsInJSFile(file.AsNode()), tstransforms.NewImportElisionTransformer)
	run(true, tstransforms.NewRuntimeSyntaxTransformer)
	run(o.ExperimentalDecorators.IsTrue(), tstransforms.NewLegacyDecoratorsTransformer)
	run(o.GetJSXTransformEnabled() && file.LanguageVariant == core.LanguageVariantJSX, jsxtransforms.NewJSXTransformer)
	run(true, estransforms.GetESTransformer)
	run(true, estransforms.NewUseStrictTransformer)
	run(true, moduleTransformer)
	run(!o.GetIsolatedModules(), inliners.NewConstEnumInliningTransformer)
	return file
}

type moduleHost struct {
	compiler.CompilerHost
	file *ast.SourceFile
}

// The parser pack also contains bundled:/// URLs. Do not feed those into
// the test filesystem as absolute disk paths.
type moduleFS struct {
	vfs.FS
	file *ast.SourceFile
}

func (h moduleFS) FileExists(name tspath.RootedFilePath) bool { return name == h.file.FileName() }

func (h moduleHost) GetSourceFile(o ast.SourceFileParseOptions) *ast.SourceFile {
	if o.FileName == h.file.FileName() {
		return h.file
	}
	return nil
}

func (j *job) checked(ec *printer.EmitContext, file *ast.SourceFile, variant string) *ast.SourceFile {
	opts := &core.CompilerOptions{Target: core.ScriptTargetESNext, Module: core.ModuleKindESNext, NoLib: core.TSTrue, NoResolve: core.TSTrue, SingleThreaded: core.TSTrue, AllowJs: core.TSTrue, AllowNonTsExtensions: core.TSTrue, ResolveJsonModule: core.TSTrue}
	chain := strings.HasPrefix(variant, "modules-chain-")
	// With options, all that compiler/emitter.go getScriptTransformers runs, else without JSX, the target and "use strict".
	whole := strings.Contains(variant, "@")
	if chain {
		name, _, _ := strings.Cut(variant, "@")
		parts := strings.Split(name, "-")
		opts.Target = core.ScriptTarget(number(parts[2]))
		opts.Module = core.ModuleKind(number(parts[3]))
		opts.ExperimentalDecorators = core.TSTrue
		opts.EmitDecoratorMetadata = core.TSTrue
		if len(parts) > 4 && parts[4] == "helpers" {
			opts.ImportHelpers = core.TSTrue
			opts.RewriteRelativeImportExtensions = core.TSTrue
			opts.Jsx = core.JsxEmitPreserve
		}
		if whole {
			opts.ExperimentalDecorators = core.TSUnknown
			opts.EmitDecoratorMetadata = core.TSUnknown
			setOptions(opts, variant)
		}
	}
	fs := moduleFS{vfstest.FromMap(map[string]string{}, tspath.CaseSensitive), file}
	h := moduleHost{compiler.NewCompilerHost(fs, "/", nil, nil, nil), file}
	cfg := tsoptions.NewParsedCommandLine(opts, []tspath.RootedFilePath{file.FileName()}, nil, "/", tspath.CaseSensitive)
	ctx := context.Background()
	program, err := compiler.NewProgram(ctx, compiler.ProgramOptions{Config: cfg, Host: h})
	if err != nil {
		panic(err)
	}
	program.BindSourceFiles()
	if len(program.SourceFiles()) != 1 || program.SourceFiles()[0] != file {
		panic("single-file checker could not load source")
	}
	checker, done := program.GetTypeChecker(ctx)
	defer done()
	r := &answers{EmitResolver: checker.NewEmitResolver(ec)}
	opt := &transformers.TransformOptions{CompilerOptions: opts, Context: ec, Resolver: binder.NewReferenceResolver(opts, binder.ReferenceResolverHooks{}), EmitResolver: r, CaseSensitivity: tspath.CaseSensitive, GetEmitModuleFormatOfFile: program.GetEmitModuleFormatOfFile}
	format := program.GetEmitModuleFormatOfFile(file)
	if whole {
		withNames := &namedAnswers{checked{r}, newNames(opts)}
		opt.EmitResolver = withNames
		opt.Resolver = withNames
		r.entity(r.EmitResolver.GetJsxFactoryEntity(file.AsNode()))
		r.entity(r.EmitResolver.GetJsxFragmentFactoryEntity(file.AsNode()))
		file = wholeChain(opt, file)
		put(&j.out, "calls", string(append([]byte{byte(format)}, r.calls...)))
		return file
	}
	if chain {
		file = tstransforms.NewMetadataTransformer(opt).TransformSourceFile(file)
	}
	file = tstransforms.NewTypeEraserTransformer(opt).TransformSourceFile(file)
	if variant == "modules-elision" || (chain && !ast.IsInJSFile(file.AsNode())) {
		file = tstransforms.NewImportElisionTransformer(opt).TransformSourceFile(file)
	}
	if variant == "modules-values" || chain {
		file = tstransforms.NewRuntimeSyntaxTransformer(opt).TransformSourceFile(file)
	}
	if chain {
		file = tstransforms.NewLegacyDecoratorsTransformer(opt).TransformSourceFile(file)
		switch opts.Module {
		case core.ModuleKindPreserve:
			file = moduletransforms.NewESModuleTransformer(opt).TransformSourceFile(file)
		case core.ModuleKindAMD, core.ModuleKindUMD, core.ModuleKindSystem:
			file = moduletransforms.NewCommonJSModuleTransformer(opt).TransformSourceFile(file)
		default:
			file = moduletransforms.NewImpliedModuleTransformer(opt).TransformSourceFile(file)
		}
	}
	if variant == "modules-inline" || chain {
		file = inliners.NewConstEnumInliningTransformer(opt).TransformSourceFile(file)
	}
	put(&j.out, "calls", string(append([]byte{byte(format)}, r.calls...)))
	return file
}
