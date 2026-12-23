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
	"es":               estransforms.GetESTransformer,
}

var targets = map[string]core.ScriptTarget{
	"es2015": core.ScriptTargetES2015, "es2016": core.ScriptTargetES2016, "es2017": core.ScriptTargetES2017, "es2018": core.ScriptTargetES2018,
	"es2019": core.ScriptTargetES2019, "es2020": core.ScriptTargetES2020, "es2021": core.ScriptTargetES2021, "es2022": core.ScriptTargetES2022,
	"es2026": core.ScriptTargetES2026, "esnext": core.ScriptTargetESNext,
}

// Knows no value of any enum member. Any other question about types panics.
type noValues struct{ printer.EmitResolver }

func (noValues) GetEnumMemberValue(*ast.Node) (result evaluator.Result) { return }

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
	opts := &transformers.TransformOptions{
		CompilerOptions: options, Context: ec, EmitResolver: noValues{},
		Resolver: binder.NewReferenceResolver(options, binder.ReferenceResolverHooks{}),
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
