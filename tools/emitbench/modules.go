package main

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/evaluator"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/moduletransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// Exercise fallback paths where the binder alone has no answer. These variants
// measure the transform with identical resolver inputs, not checker correctness.
type fallbackResolver struct{ printer.EmitResolver }

func (fallbackResolver) GetTypeReferenceSerializationKind(*ast.Node, *ast.Node) printer.TypeReferenceSerializationKind {
	return printer.TypeReferenceSerializationKindUnknown
}
func (fallbackResolver) GetEnumMemberValue(*ast.Node) evaluator.Result { return evaluator.Result{} }

func moduleFile(ec *printer.EmitContext, file *ast.SourceFile, variant string) *ast.SourceFile {
	binder.BindSourceFile(file)
	options := &core.CompilerOptions{Module: core.ModuleKindESNext, Target: core.ScriptTargetESNext}
	factory := moduletransforms.NewESModuleTransformer
	switch variant {
	case "modules-runtime", "modules-runtime-node", "modules-runtime-preserve":
		if variant == "modules-runtime-node" {
			options.Module = core.ModuleKindNodeNext
		}
		if variant == "modules-runtime-preserve" {
			options.Module = core.ModuleKindPreserve
		}
	case "modules-metadata", "modules-metadata-2015":
		options.ExperimentalDecorators = core.TSTrue
		options.EmitDecoratorMetadata = core.TSTrue
		if variant == "modules-metadata-2015" {
			options.Target = core.ScriptTargetES2015
			options.StrictNullChecks = core.TSFalse
		}
	case "modules-legacy", "modules-legacy-2015":
		options.ExperimentalDecorators = core.TSTrue
		if variant == "modules-legacy-2015" {
			options.Target = core.ScriptTargetES2015
		}
		factory = tstransforms.NewLegacyDecoratorsTransformer
	case "modules-es2015":
		options.Module = core.ModuleKindES2015
	case "modules-esnext":
	case "modules-preserve":
		options.Module = core.ModuleKindPreserve
	case "modules-node":
		options.Module = core.ModuleKindNodeNext
	case "modules-rewrite":
		options.RewriteRelativeImportExtensions = core.TSTrue
		options.IsolatedModules = core.TSTrue
		options.Jsx = core.JsxEmitPreserve
	case "modules-commonjs":
		options.Module = core.ModuleKindCommonJS
		factory = moduletransforms.NewCommonJSModuleTransformer
	default:
		panic("unknown variant")
	}
	opt := &transformers.TransformOptions{
		CompilerOptions: options, Context: ec, Resolver: binder.NewReferenceResolver(options, binder.ReferenceResolverHooks{}),
		CaseSensitivity:           tspath.CaseSensitive,
		GetEmitModuleFormatOfFile: func(ast.HasFileName) core.ModuleKind { return options.Module },
	}
	opt.EmitResolver = fallbackResolver{}
	if options.EmitDecoratorMetadata.IsTrue() {
		return tstransforms.NewMetadataTransformer(opt).TransformSourceFile(file)
	}
	file = tstransforms.NewTypeEraserTransformer(opt).TransformSourceFile(file)
	if variant == "modules-runtime" || variant == "modules-runtime-node" || variant == "modules-runtime-preserve" {
		file = tstransforms.NewRuntimeSyntaxTransformer(opt).TransformSourceFile(file)
		if variant == "modules-runtime" {
			return file
		}
	}
	return factory(opt).TransformSourceFile(file)
}
