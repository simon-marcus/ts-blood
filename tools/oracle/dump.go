package testrunner

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func dumpFiles(paths []string) {
	// Bound the number of retained dumps and preserve argument order.
	for batch := range slices.Chunk(paths, runtime.GOMAXPROCS(0)) {
		results := make([]string, len(batch))
		var wg sync.WaitGroup
		for i, path := range batch {
			wg.Go(func() { results[i] = dumpFile(path) })
		}
		wg.Wait()
		for _, result := range results {
			_, err := os.Stdout.WriteString(result)
			must(err)
		}
	}
}

func dumpFile(path string) string {
	raw, err := os.ReadFile(path)
	must(err)
	abs, err := filepath.Abs(path)
	must(err)
	name := tspath.RootedFilePathFromAbsolute(abs)
	opts := ast.SourceFileParseOptions{FileName: name, PathKey: tspath.CaseSensitive.PathKey(name.AsPath())}
	kind := core.EnsureScriptKindFromFileName(name)
	var r record
	text := string(raw)
	describe(&r, opts, text, kind)
	dump(&r, opts, text, kind)
	var wrapped record
	wrapped.field("file", r.String())
	return wrapped.String()
}

func describe(r *record, opts ast.SourceFileParseOptions, text string, kind core.ScriptKind) {
	r.field("path", opts.FileName.AsString())
	r.json("parseOptions", opts)
	r.field("scriptKind", kind.String())
	r.field("text", text)
}

// The cached host reuses library ASTs, possibly already bound. Cache only
// their hashes by pointer. Parse fresh for every distinct stage input.
var libraryHashes sync.Map

func sourceHash(f *ast.SourceFile) string {
	library := bundled.IsBundled(f.FileName().AsString()) || strings.HasPrefix(f.FileName().AsString(), "/.lib/")
	if library {
		if hash, ok := libraryHashes.Load(f); ok {
			return hash.(string)
		}
	}
	hash := dumpHash(f.ParseOptions(), f.Text(), f.ScriptKind)
	if library {
		libraryHashes.Store(f, hash)
	}
	return hash
}

func dumpHash(opts ast.SourceFileParseOptions, text string, kind core.ScriptKind) string {
	var r record
	describe(&r, opts, text, kind)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(r.String())))
	if _, loaded := blobs.LoadOrStore(hash, true); !loaded {
		dump(&r, opts, text, kind)
		output.add("file "+hash, r.String())
		output.count("files")
	}
	return hash
}

func dumpCase(r *record, c *compilerTest, payload *testCaseContent) {
	if payload.tsConfig != nil {
		r.field("config", sourceHash(payload.tsConfig.ConfigFile.SourceFile))
	}
	seen := map[tspath.PathKey]bool{}
	for _, sf := range c.result.Program.GetSourceFiles() {
		r.field("file", sourceHash(sf))
		seen[sf.PathKey()] = true
	}
	// Include unreferenced units (e.g. package.json) separately. They never
	// entered the program, so they have no program-supplied module indicator.
	for _, unit := range payload.testUnitData {
		name := tspath.ToRootedFilePath(unit.name, c.currentDirectory)
		key := c.harnessOptions.CaseSensitivity.PathKey(name.AsPath())
		if !seen[key] {
			opts := ast.SourceFileParseOptions{FileName: name, PathKey: key}
			r.field("other", dumpHash(opts, unit.content, core.EnsureScriptKindFromFileName(name)))
		}
	}
}

func kindName(k ast.Kind) string { return strings.TrimPrefix(k.String(), "Kind") }

func dump(r *record, opts ast.SourceFileParseOptions, text string, kind core.ScriptKind) {
	if stage == "scan" {
		s := scanner.NewScanner()
		switch kind {
		case core.ScriptKindJS, core.ScriptKindJSX, core.ScriptKindTSX, core.ScriptKindJSON:
			s.SetLanguageVariant(core.LanguageVariantJSX)
		}
		s.SetText(text)
		for {
			// TokenValue persists across punctuation unless explicitly reset.
			s.ResetTokenState(s.TokenEnd())
			k := s.Scan()
			r.field("token", fmt.Sprintf("%s %d %d %d\n%s", kindName(k), s.TokenStart(), s.TokenEnd(), s.TokenFlags(), s.TokenValue()))
			if k == ast.KindEndOfFile {
				break
			}
		}
		return
	}
	f := parser.ParseSourceFile(opts, text, kind)
	if stage == "bind" {
		binder.BindSourceFile(f)
	}
	tree := walk(r, f)
	if stage == "bind" {
		bindings(r, f, tree)
		diagnostics(r, "bindDiagnostic", f.BindDiagnostics())
	} else {
		diagnostics(r, "diagnostic", f.Diagnostics())
		diagnostics(r, "jsDiagnostic", f.JSDiagnostics())
		diagnostics(r, "jsdocDiagnostic", f.JSDocDiagnostics())
		facts(r, f, tree)
	}
}

type numbering[T comparable] struct {
	ids   map[T]int
	items []T
}

func (n *numbering[T]) id(item T) int {
	var zero T
	if item == zero {
		return 0
	}
	if id := n.ids[item]; id != 0 {
		return id
	}
	if n.ids == nil {
		n.ids = make(map[T]int)
	}
	n.items = append(n.items, item)
	n.ids[item] = len(n.items)
	return len(n.items)
}

type nodes = numbering[*ast.Node]

func walk(r *record, f *ast.SourceFile) *nodes {
	var tree nodes
	depth := 0
	var visitor *ast.NodeVisitor
	visit := func(n *ast.Node) *ast.Node {
		if id := tree.ids[n]; id != 0 {
			r.field("reuse", fmt.Sprintf("%d %d", depth, id))
			return n
		}
		id := tree.id(n)
		text := ""
		if lit := n.LiteralLikeData(); lit != nil {
			text = lit.Text
		} else {
			switch n.Kind {
			case ast.KindIdentifier, ast.KindPrivateIdentifier, ast.KindJSDocText, ast.KindJSDocLink, ast.KindJSDocLinkCode, ast.KindJSDocLinkPlain:
				text = n.Text()
			}
		}
		r.field("node", fmt.Sprintf("%d %d %s %d %d %d\n%s", id, depth, kindName(n.Kind), n.Pos(), n.End(), n.Flags, text))
		depth++
		for _, doc := range n.JSDoc(f) {
			visitor.Visit(doc)
		}
		visitor.VisitEachChild(n)
		depth--
		return n
	}
	list := func(what string, l *ast.NodeList) {
		r.field(what, fmt.Sprintf("%d %d %d %t %d", depth, l.Pos(), l.End(), l.HasTrailingComma(), len(l.Nodes)))
		for _, child := range l.Nodes {
			visit(child)
		}
	}
	visitor = ast.NewNodeVisitor(visit, nil, ast.NodeVisitorHooks{
		VisitNodes: func(l *ast.NodeList, _ *ast.NodeVisitor) *ast.NodeList {
			if l != nil {
				list("list", l)
			}
			return l
		},
		VisitModifiers: func(m *ast.ModifierList, _ *ast.NodeVisitor) *ast.ModifierList {
			if m != nil {
				list("modifiers", &m.NodeList)
			}
			return m
		},
	})
	visit(f.AsNode())
	return &tree
}

func diagnostics(r *record, field string, ds []*ast.Diagnostic) {
	var visit func(*ast.Diagnostic, int)
	visit = func(d *ast.Diagnostic, depth int) {
		r.field(field, fmt.Sprintf("%d %d %d %d\n%s", d.Code(), d.Pos(), d.Len(), depth, d.String()))
		for _, child := range d.MessageChain() {
			visit(child, depth+1)
		}
	}
	for _, d := range ds {
		visit(d, 0)
	}
}

func facts(r *record, f *ast.SourceFile, tree *nodes) {
	r.field("languageVariant", f.LanguageVariant.String())
	r.json("isDeclarationFile", f.IsDeclarationFile)
	r.json("externalModuleIndicator", tree.ids[f.ExternalModuleIndicator])
	r.json("commonJSModuleIndicator", tree.ids[f.CommonJSModuleIndicator])
	for _, imp := range f.Imports() {
		r.field("import", fmt.Sprintf("%d %d %d\n%s", tree.ids[imp], imp.Pos(), imp.End(), imp.Text()))
	}
	for _, aug := range f.ModuleAugmentations {
		r.field("augmentation", fmt.Sprintf("%d %d %d\n%s", tree.ids[aug], aug.Pos(), aug.End(), aug.Text()))
	}
	for _, name := range f.AmbientModuleNames {
		r.field("ambient", name)
	}
	refs := func(field string, refs []*ast.FileReference) {
		for _, ref := range refs {
			r.field(field, fmt.Sprintf("%d %d %d %t\n%s", ref.Pos(), ref.End(), ref.ResolutionMode, ref.Preserve, ref.FileName))
		}
	}
	refs("reference", f.ReferencedFiles)
	refs("typeReference", f.TypeReferenceDirectives)
	refs("libReference", f.LibReferenceDirectives)
	for _, p := range f.Pragmas {
		var pr record
		pr.field("name", p.Name)
		pr.field("range", fmt.Sprintf("%d %d %s %t", p.Pos(), p.End(), kindName(p.Kind), p.HasTrailingNewLine))
		for _, key := range slices.Sorted(maps.Keys(p.Args)) {
			a := p.Args[key]
			pr.field("arg", fmt.Sprintf("%s %d %d\n%s", key, a.Pos(), a.End(), a.Value))
		}
		r.field("pragma", pr.String())
	}
	for _, d := range f.CommentDirectives {
		r.field("commentDirective", fmt.Sprintf("%d %d %d", d.Loc.Pos(), d.Loc.End(), d.Kind))
	}
	if d := f.CheckJsDirective; d != nil {
		r.field("checkJs", fmt.Sprintf("%d %d %t", d.Range.Pos(), d.Range.End(), d.Enabled))
	}
	r.field("identifierCount", strconv.Itoa(f.IdentifierCount))
}
