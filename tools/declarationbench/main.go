// The Go checker supplies the scalar answers unavailable from a ReferenceResolver.
// Also transport primitive type kinds. Never replay printed fragments.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/evaluator"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
	"github.com/microsoft/TypeScript/tsc/internal/nodebuilder"
	"github.com/microsoft/TypeScript/tsc/internal/outputpaths"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/sourcemap"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/declarations"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type host struct {
	compiler.CompilerHost
	file *ast.SourceFile
}

func (h host) GetSourceFile(o ast.SourceFileParseOptions) *ast.SourceFile {
	if o.FileName == h.file.FileName() {
		return h.file
	}
	return nil
}

type emitHost struct{ *compiler.Program }

func (h emitHost) GetOutputPathsFor(f *ast.SourceFile, force bool) declarations.OutputPaths {
	return outputpaths.GetOutputPathsFor(f, h.Options(), h, outputpaths.ForceEmitPaths{Dts: force})
}

type unsupported string

type tracking struct {
	nodebuilder.SymbolTracker
	r *recorder
}

func (t tracking) ReportInferenceFallback(n *ast.Node) {
	if t.r.isolated {
		if n == nil || n.Pos() < 0 {
			panic(unsupported("synthetic fallback"))
		}
		implicit := ast.IsParameterDeclaration(n) && !ast.IsSetAccessorDeclaration(n.Parent) && t.r.RequiresAddingImplicitUndefinedUnsafe(n, nil, nil)
		t.r.record(24, n, implicit)
		t.r.calls = binary.LittleEndian.AppendUint32(t.r.calls, uint32(n.Kind))
	}
	t.SymbolTracker.ReportInferenceFallback(n)
}

func (t tracking) ReportInaccessibleThisError() {
	t.r.calls = append(t.r.calls, 27)
	t.SymbolTracker.ReportInaccessibleThisError()
}

type recorder struct {
	isolated bool
	printer.EmitResolver
	calls []byte
}

func (r *recorder) record(op byte, n *ast.Node, v bool) bool {
	if v {
		op |= 128
	}
	r.calls = append(r.calls, op)
	r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(n.Pos()))
	r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(n.End()))
	return v
}
func (r *recorder) GetElementAccessExpressionName(n *ast.ElementAccessExpression) string {
	value := r.EmitResolver.GetElementAccessExpressionName(n)
	r.record(23, n.AsNode(), value != "")
	if value != "" {
		r.scalar(1, value)
	}
	return value
}
func (r *recorder) GetReferencedMemberValueDeclaration(n *ast.Node) *ast.Node {
	v := r.EmitResolver.GetReferencedMemberValueDeclaration(n)
	r.record(21, n, v != nil)
	return v
}
func (r *recorder) IsThisPropertyAssignmentDeclarationRedundant(n *ast.Node) bool {
	return r.record(22, n, r.EmitResolver.IsThisPropertyAssignmentDeclarationRedundant(n))
}
func (r *recorder) IsExpandoFunctionDeclarationUnsafe(n *ast.Node) bool {
	return r.record(28, n, r.EmitResolver.IsExpandoFunctionDeclarationUnsafe(n))
}
func (r *recorder) GetReferencedValueDeclarationUnsafe(n *ast.IdentifierNode) *ast.Declaration {
	d := r.EmitResolver.GetReferencedValueDeclarationUnsafe(n)
	r.record(29, n, d != nil)
	if d != nil {
		r.position(d)
	}
	return d
}
func (r *recorder) GetPropertiesOfContainerFunction(n *ast.Node) []*ast.Symbol {
	props := r.EmitResolver.GetPropertiesOfContainerFunction(n)
	var values []*ast.Node
	for _, s := range props {
		if d := s.ValueDeclaration(); ast.IsExpandoPropertyDeclaration(d) {
			values = append(values, d)
		}
	}
	r.record(25, n, len(values) > 0)
	if len(values) > 0 {
		r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(len(values)))
		for _, d := range values {
			r.position(d)
		}
	}
	return props
}
func (r *recorder) position(n *ast.Node) {
	if n == nil {
		r.calls = append(r.calls, make([]byte, 12)...)
		return
	}
	for _, v := range []uint32{uint32(n.Pos()), uint32(n.End()), uint32(n.Kind)} {
		r.calls = binary.LittleEndian.AppendUint32(r.calls, v)
	}
}
func (r *recorder) accessibility(v printer.SymbolAccessibilityResult) {
	if v.Accessibility == printer.SymbolAccessibilityAccessible || v.Accessibility == printer.SymbolAccessibilityNotResolved {
		return
	}
	r.calls = append(r.calls, 26)
	r.position(v.ErrorNode)
	var tag byte
	if v.Accessibility == printer.SymbolAccessibilityCannotBeNamed {
		tag = 1
	}
	r.scalar(tag, v.ErrorSymbolName)
	r.scalar(0, v.ErrorModuleName)
}
func (r *recorder) IsSymbolAccessible(s *ast.Symbol, e *ast.Node, m ast.SymbolFlags, mark bool) printer.SymbolAccessibilityResult {
	v := r.EmitResolver.IsSymbolAccessible(s, e, m, mark)
	r.accessibility(v)
	return v
}
func (r *recorder) IsDeclarationVisible(n *ast.Node) bool {
	return r.record(1, n, r.EmitResolver.IsDeclarationVisible(n))
}
func (r *recorder) GetEffectiveDeclarationFlags(n *ast.Node, mask ast.ModifierFlags) ast.ModifierFlags {
	v := r.EmitResolver.GetEffectiveDeclarationFlags(n, mask)
	if mask == ast.ModifierFlagsPrivate {
		r.record(2, n, v != 0)
	} else if mask == ast.ModifierFlagsDefault {
		r.record(3, n, v != 0)
	} else {
		panic("unexpected mask")
	}
	return v
}
func (r *recorder) IsImplementationOfOverload(n *ast.Node) bool {
	return r.record(4, n, r.EmitResolver.IsImplementationOfOverload(n))
}
func (r *recorder) IsOptionalParameter(n *ast.Node) bool {
	return r.record(5, n, r.EmitResolver.IsOptionalParameter(n))
}
func (r *recorder) RequiresAddingImplicitUndefined(n *ast.Node, s *ast.Symbol, e *ast.Node) bool {
	return r.record(6, n, r.EmitResolver.RequiresAddingImplicitUndefined(n, s, e))
}
func (r *recorder) IsLiteralConstDeclaration(n *ast.Node) bool {
	return r.record(7, n, r.EmitResolver.IsLiteralConstDeclaration(n))
}
func (r *recorder) IsExpandoFunctionDeclaration(n *ast.Node) bool {
	return r.record(8, n, r.EmitResolver.IsExpandoFunctionDeclaration(n))
}
func (r *recorder) IsImportRequiredByAugmentation(n *ast.ImportDeclaration) bool {
	return r.record(9, n.AsNode(), r.EmitResolver.IsImportRequiredByAugmentation(n))
}
func (r *recorder) IsLateBound(n *ast.Node) bool {
	return r.record(10, n, r.EmitResolver.IsLateBound(n))
}
func (r *recorder) IsDefinitelyReferenceToGlobalSymbolObject(n *ast.Node) bool {
	return r.record(11, n, r.EmitResolver.IsDefinitelyReferenceToGlobalSymbolObject(n))
}
func (r *recorder) IsEntityNameVisible(n, e *ast.Node) printer.SymbolAccessibilityResult {
	v := r.EmitResolver.IsEntityNameVisible(n, e)
	r.accessibility(v)
	r.record(12, n, len(v.AliasesToMakeVisible) > 0)
	if len(v.AliasesToMakeVisible) > 0 {
		r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(len(v.AliasesToMakeVisible)))
		for _, a := range v.AliasesToMakeVisible {
			r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(a.Pos()))
			r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(a.End()))
		}
	}
	return v
}
func (r *recorder) CreateLateBoundIndexSignatures(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) []*ast.Node {
	v := r.EmitResolver.CreateLateBoundIndexSignatures(n, e, f, i, tracking{t, r})
	if len(v) > 0 {
		panic(unsupported("late index signatures"))
	}
	r.record(13, n, false)
	return v
}
func (r *recorder) primitive(n, v *ast.Node, op byte, reason string) *ast.Node {
	r.record(op, n, v != nil)
	if v != nil {
		if !ast.IsKeywordTypeNode(v) || v.Pos() >= 0 {
			panic(unsupported(reason))
		}
		r.scalar(8, string(binary.LittleEndian.AppendUint32(nil, uint32(v.Kind))))
	}
	return v
}
func (r *recorder) CreateTypeOfDeclaration(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) *ast.Node {
	return r.primitive(n, r.EmitResolver.CreateTypeOfDeclaration(n, e, f, i, tracking{t, r}), 17, "inferred declaration")
}
func (r *recorder) CreateReturnTypeOfSignatureDeclaration(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) *ast.Node {
	return r.primitive(n, r.EmitResolver.CreateReturnTypeOfSignatureDeclaration(n, e, f, i, tracking{t, r}), 18, "inferred return")
}
func (r *recorder) CreateTypeParametersOfSignatureDeclaration(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) []*ast.Node {
	panic(unsupported("inferred type parameters"))
}
func (r *recorder) CreateLiteralConstValue(n *ast.Node, t nodebuilder.SymbolTracker) *ast.Node {
	v := r.EmitResolver.CreateLiteralConstValue(n, tracking{t, r})
	r.record(16, n, v != nil)
	if v != nil {
		switch v.Kind {
		case ast.KindStringLiteral:
			r.scalar(1, v.Text())
		case ast.KindNumericLiteral:
			r.scalar(2, v.Text())
		case ast.KindTrueKeyword:
			r.scalar(3, "")
		case ast.KindFalseKeyword:
			r.scalar(4, "")
		case ast.KindBigIntLiteral:
			r.scalar(5, v.Text())
		case ast.KindPrefixUnaryExpression:
			x := v.AsPrefixUnaryExpression()
			if x.Operator != ast.KindMinusToken || x.Operand.Kind != ast.KindNumericLiteral {
				panic(unsupported("non-numeric literal prefix"))
			}
			r.scalar(6, x.Operand.Text())
		default:
			panic(unsupported("symbolic literal const"))
		}
	}
	return v
}
func (r *recorder) CreateTypeOfExpression(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) *ast.Node {
	return r.primitive(n, r.EmitResolver.CreateTypeOfExpression(n, e, f, i, tracking{t, r}), 19, "inferred expression")
}
func (r *recorder) TryJSTypeNodeToTypeNode(n, e *ast.Node, f nodebuilder.Flags, i nodebuilder.InternalFlags, t nodebuilder.SymbolTracker) *ast.Node {
	return r.primitive(n, r.EmitResolver.TryJSTypeNodeToTypeNode(n, e, f, i, tracking{t, r}), 20, "JS type")
}
func (r *recorder) scalar(tag byte, text string) {
	r.calls = append(r.calls, tag)
	r.calls = binary.LittleEndian.AppendUint32(r.calls, uint32(len(text)))
	r.calls = append(r.calls, text...)
}
func (r *recorder) GetEnumMemberValue(n *ast.Node) evaluator.Result {
	v := r.EmitResolver.GetEnumMemberValue(n)
	r.record(15, n, v.Value != nil)
	if v.HasExternalReferences {
		r.calls = append(r.calls, 1)
	} else {
		r.calls = append(r.calls, 0)
	}
	switch x := v.Value.(type) {
	case nil:
	case string:
		r.scalar(1, x)
	case jsnum.Number:
		r.scalar(7, string(binary.LittleEndian.AppendUint64(nil, math.Float64bits(float64(x)))))
	default:
		panic("unexpected enum value")
	}
	return v
}

func (j *job) print() {
	defer func() {
		if err := recover(); err != nil {
			reason, ok := err.(unsupported)
			if !ok {
				panic(fmt.Sprintf("%s: %v", j.key, err))
			}
			j.out.Reset()
			put(&j.out, "skip", string(reason))
		}
	}()
	file := parser.ParseSourceFile(j.opts, j.text, j.kind)
	if file.IsDeclarationFile {
		panic(unsupported("declaration input"))
	}

	if ast.IsJsonSourceFile(file) {
		panic(unsupported("JSON input"))
	}
	opts := &core.CompilerOptions{AllowNonTsExtensions: core.TSTrue, NoLib: core.TSTrue, NoResolve: core.TSTrue, SingleThreaded: core.TSTrue, Declaration: core.TSTrue, AllowJs: core.TSTrue, Target: core.ScriptTargetESNext, Module: core.ModuleKindESNext}
	if os.Getenv("ISOLATED") == "1" {
		opts.IsolatedDeclarations = core.TSTrue
		opts.AllowJs = core.TSFalse
		if file.IsJS() {
			panic(unsupported("JavaScript input"))
		}
	}
	fs := vfstest.FromMap(map[string]string{string(file.FileName()): j.text}, tspath.CaseSensitive)
	h := host{compiler.NewCompilerHost(fs, "/", nil, nil, nil), file}
	cfg := tsoptions.NewParsedCommandLine(opts, []tspath.RootedFilePath{file.FileName()}, nil, "/", tspath.CaseSensitive)
	ctx := context.Background()
	program, err := compiler.NewProgram(ctx, compiler.ProgramOptions{Config: cfg, Host: h})
	if err != nil {
		panic(err)
	}
	program.BindSourceFiles()
	if len(program.SourceFiles()) != 1 || program.SourceFiles()[0] != file {
		panic(unsupported("not loaded"))
	}

	checker, done := program.GetTypeChecker(ctx)
	defer done()
	ec := printer.NewEmitContext()
	r := &recorder{EmitResolver: checker.NewEmitResolver(ec), isolated: opts.IsolatedDeclarations.IsTrue()}
	start := time.Now()
	tx := declarations.NewDeclarationTransformer(emitHost{program}, r, opts, "/out.d.ts")
	root := tx.TransformSourceFile(file)
	p := printer.NewPrinter(printer.PrinterOptions{NewLine: core.NewLineKindLF, NoEmitHelpers: true, OnlyPrintJSDocStyle: true, OmitBraceSourceMapPositions: true, Target: core.ScriptTargetESNext}, printer.PrintHandlers{}, ec)
	w := printer.NewTextWriter("\n", 0)
	g := sourcemap.NewGenerator("out.d.ts", "", "/", tspath.CaseSensitive)
	p.Write(root.AsNode(), root, w, g)
	m := g.String()
	j.elapsed = time.Since(start)
	put(&j.out, "calls", string(r.calls))
	put(&j.out, "text", w.String())
	put(&j.out, "map", m)
	var buf bytes.Buffer
	for _, d := range tx.GetDiagnostics() {
		diagnostic(&buf, d)
	}
	put(&j.out, "diagnostics", buf.String())
}

// The libraries are the same trees in all programs.
type checkedHost struct{ compiler.CompilerHost }

var libraries collections.SyncMap[tspath.RootedFilePath, *ast.SourceFile]

func (h checkedHost) GetSourceFile(o ast.SourceFileParseOptions) *ast.SourceFile {
	if !strings.HasPrefix(o.FileName.AsString(), bundled.LibPath().AsString()) {
		return h.CompilerHost.GetSourceFile(o)
	}
	if f, ok := libraries.Load(o.FileName); ok {
		return f
	}
	f, _ := libraries.LoadOrStore(o.FileName, h.CompilerHost.GetSourceFile(o))
	return f
}

// REPEAT emits each file so often with the same checker, 0 only loads and binds. For the instruction counts of the emit.
var repeat = func() int {
	if s := os.Getenv("REPEAT"); s != "" {
		return number(s)
	}
	return 1
}()

// The file is a program of its own with lib.es2022.d.ts. Its checker has not checked anything.
func (j *job) check() {
	defer func() {
		if err := recover(); err != nil {
			reason, ok := err.(unsupported)
			if !ok {
				reason = unsupported(fmt.Sprintf("Go panics: %v", err))
			}
			j.out.Reset()
			put(&j.out, "skip", string(reason))
		}
	}()
	opts := &core.CompilerOptions{AllowNonTsExtensions: core.TSTrue, SingleThreaded: core.TSTrue, Declaration: core.TSTrue, AllowJs: core.TSTrue, Target: core.ScriptTargetESNext, Module: core.ModuleKindESNext, Lib: []string{"lib.es2022.d.ts"}}
	name := j.opts.FileName
	fs := bundled.WrapFS(vfstest.FromMap(map[string]string{string(name): j.text}, tspath.CaseSensitive))
	cfg := tsoptions.NewParsedCommandLine(opts, []tspath.RootedFilePath{name}, nil, "/", tspath.CaseSensitive)
	ctx := context.Background()
	program, err := compiler.NewProgram(ctx, compiler.ProgramOptions{Config: cfg, Host: checkedHost{compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)}})
	if err != nil {
		panic(err)
	}
	program.BindSourceFiles()
	file := program.GetSourceFile(name)
	if file == nil {
		panic(unsupported("not loaded"))
	}
	if file.IsDeclarationFile {
		panic(unsupported("declaration input"))
	}
	if ast.IsJsonSourceFile(file) {
		panic(unsupported("JSON input"))
	}
	checker, done := program.GetTypeChecker(ctx)
	defer done()
	for i := range repeat {
		ec := printer.NewEmitContext()
		start := time.Now()
		tx := declarations.NewDeclarationTransformer(emitHost{program}, checker.NewEmitResolver(ec), opts, "/out.d.ts")
		root := tx.TransformSourceFile(file)
		p := printer.NewPrinter(printer.PrinterOptions{NewLine: core.NewLineKindLF, NoEmitHelpers: true, OnlyPrintJSDocStyle: true, OmitBraceSourceMapPositions: true, Target: core.ScriptTargetESNext}, printer.PrintHandlers{}, ec)
		w := printer.NewTextWriter("\n", 0)
		g := sourcemap.NewGenerator("out.d.ts", "", "/", tspath.CaseSensitive)
		p.Write(root.AsNode(), root, w, g)
		m := g.String()
		j.elapsed += time.Since(start)
		if i > 0 {
			continue
		}
		put(&j.out, "text", w.String())
		put(&j.out, "map", m)
		var buf bytes.Buffer
		for _, d := range tx.GetDiagnostics() {
			diagnostic(&buf, d)
		}
		put(&j.out, "diagnostics", buf.String())
	}
}
func diagnostic(buf *bytes.Buffer, d *ast.Diagnostic) {
	fmt.Fprintf(buf, "%d %d %d %d ", d.Code(), d.Pos(), d.End(), len(d.MessageArgs()))
	for _, a := range d.MessageArgs() {
		fmt.Fprintf(buf, "%d:%s", len(a), a)
	}
	fmt.Fprintf(buf, " %d\n", len(d.RelatedInformation()))
	for _, r := range d.RelatedInformation() {
		diagnostic(buf, r)
	}
}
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

type job struct {
	elapsed time.Duration
	key     string
	opts    ast.SourceFileParseOptions
	kind    core.ScriptKind
	text    string
	out     bytes.Buffer
}

func main() {
	data, err := os.ReadFile(os.Args[1])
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

	var wg sync.WaitGroup
	next := make(chan *job)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for j := range next {
				if os.Getenv("CHECKER") == "1" {
					j.check()
				} else {
					j.print()
				}
			}
		})
	}
	for _, j := range jobs {
		next <- j
	}
	close(next)
	wg.Wait()
	f, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	var table, body bytes.Buffer
	var elapsed time.Duration
	for _, j := range jobs {
		fmt.Fprintf(&table, "%s\t%d\t%d\n", j.key, body.Len(), j.out.Len())
		body.Write(j.out.Bytes())
		elapsed += j.elapsed
	}
	fmt.Println("Go successful transforms, recorded queries, print and maps:", elapsed)
	var head bytes.Buffer
	put(&head, "stage", "emit")
	put(&head, "index", table.String())
	f.Write(head.Bytes())
	f.Write(body.Bytes())
	if err := f.Close(); err != nil {
		panic(err)
	}
}
func (r *recorder) IsNameResolvable(n *ast.Node, name string) bool {
	return r.record(14, n, r.EmitResolver.IsNameResolvable(n, name))
}
