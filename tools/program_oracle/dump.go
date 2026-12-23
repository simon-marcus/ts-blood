package testrunner

import (
	"context"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func diagnostics(r *record, stage string, ds []*ast.Diagnostic) {
	for _, d := range ds {
		path := ""
		if d.File() != nil {
			path = d.File().FileName().AsString()
		}
		var v record
		v.field("location", fmt.Sprintf("%d %d %d %d\n%s", d.Code(), d.Category(), d.Pos(), d.Len(), path))
		v.field("message", d.String())
		if d.Source() != "" {
			v.field("source", d.Source())
		}
		diagnostics(&v, "chain", d.MessageChain())
		diagnostics(&v, "related", d.RelatedInformation())
		r.field(stage, v.String())
	}
}

func dumpProgram(r *record, p *compiler.Program) {
	ctx := context.Background()
	count, assigned := p.OracleAssignment(false)
	normalCount, normal := p.OracleAssignment(true)
	r.field("checkers", fmt.Sprintf("%d %d", count, normalCount))
	r.field("common", p.CommonSourceDirectory().AsString())
	for i, f := range p.GetSourceFiles() {
		r.field("file", f.FileName().AsString())
		r.field("facts", fmt.Sprintf("%d %d %t %t %t %t\n%s", assigned[i], normal[i], p.IsSourceFileDefaultLibrary(f.PathKey()), p.IsSourceFileFromExternalLibrary(f), p.SourceFileMayBeEmitted(f, false), p.SkipTypeChecking(f, false), f.PathKey()))
		for _, reason := range p.GetIncludeReasons()[f.PathKey()] {
			r.field("reason", reason.OracleReason())
		}
	}
	// These two caches also include synthetic containing files for lib and
	// automatic type references. Sort only map keys, never include reasons.
	var resolutions []string
	p.ForEachResolvedModule(func(m *module.ResolvedModule, name string, mode core.ResolutionMode, file tspath.PathKey) {
		var v record
		v.field("key", fmt.Sprintf("%s\n%d\n%s", file, mode, name))
		if m != nil {
			v.field("resolved", fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s\n%s\n%t %t %t %t", m.ResolvedFileName, m.ResolvedPath, m.OriginalPath, m.Extension, m.PackageId.String(), m.AlternateResult, m.UnclaimedContentMapperFile, m.ResolvedUsingTsExtension, m.ResolvedUsingExtraExtensions, m.IsExternalLibraryImport, m.IsCustomResolution))
			diagnostics(&v, "diagnostic", m.ResolutionDiagnostics)
		}
		resolutions = append(resolutions, v.String())
	}, nil)
	slices.Sort(resolutions)
	for _, m := range resolutions {
		r.field("module", m)
	}
	resolutions = nil
	p.ForEachResolvedTypeReferenceDirective(func(t *module.ResolvedTypeReferenceDirective, name string, mode core.ResolutionMode, file tspath.PathKey) {
		var v record
		v.field("key", fmt.Sprintf("%s\n%d\n%s", file, mode, name))
		if t != nil {
			v.field("resolved", fmt.Sprintf("%s\n%s\n%s\n%s\n%t %t", t.ResolvedFileName, t.ResolvedPath, t.OriginalPath, t.PackageId.String(), t.Primary, t.IsExternalLibraryImport))
			diagnostics(&v, "diagnostic", t.ResolutionDiagnostics)
		}
		resolutions = append(resolutions, v.String())
	}, nil)
	slices.Sort(resolutions)
	for _, t := range resolutions {
		r.field("type", t)
	}
	diagnostics(r, "config", p.GetConfigFileParsingDiagnostics())
	diagnostics(r, "syntactic", p.GetSyntacticDiagnostics(ctx, nil))
	diagnostics(r, "program", p.GetProgramDiagnostics())
	diagnostics(r, "options", p.GetOptionsDiagnostics())
	diagnostics(r, "bind", p.GetBindDiagnostics(ctx, nil))
	for _, f := range p.GetSourceFiles() {
		diagnostics(r, "include", p.GetIncludeProcessorDiagnostics(f))
	}
}

// dumpMapperInputs supplies the missing checker side of the interface only.
// No formatted text, projected locations, program diagnostics or baseline
// data are exported. The program snapshot never enters this code.
func dumpMapperInputs(r *record, p *compiler.Program) bool {
	ctx := context.Background()
	mapped := false
	for _, f := range p.GetSourceFiles() {
		if p.GetContentMapper(f) == nil {
			continue
		}
		mapped = true
		if p.SkipTypeChecking(f, false) {
			continue
		}
		c, done := p.GetTypeCheckerForFileExclusive(ctx, f)
		for _, d := range c.GetDiagnostics(ctx, f) {
			if d.File() != f {
				panic("unexpected checker file")
			}
			if len(d.MessageChain()) != 0 || len(d.RelatedInformation()) != 0 || d.Source() != "" {
				panic("unsupported checker fixture")
			}
			var v record
			v.field("file", f.FileName().AsString())
			v.field("key", string(d.MessageKey()))
			v.json("pos", d.Pos())
			v.json("end", d.End())
			v.json("args", d.MessageArgs())
			r.field("check", v.String())
		}
		done()
	}
	return mapped
}
