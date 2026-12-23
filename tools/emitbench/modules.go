package main

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/moduletransforms"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tstransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func moduleFile(ec *printer.EmitContext, file *ast.SourceFile, variant string) *ast.SourceFile {
	binder.BindSourceFile(file)
	options := &core.CompilerOptions{Module: core.ModuleKindESNext, Target: core.ScriptTargetESNext}
	factory := moduletransforms.NewESModuleTransformer
	switch variant {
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
	file = tstransforms.NewTypeEraserTransformer(opt).TransformSourceFile(file)
	return factory(opt).TransformSourceFile(file)
}
