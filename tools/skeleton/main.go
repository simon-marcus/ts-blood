// skeleton writes the Blood signatures of Go's checker, with bodies that trap, one file per topic.
//
//	cd tools/skeleton && go run . [-n] [-externals] [-review] [-plan]
//
// It never touches a file that exists, and leaves out every function that is already written somewhere in check/. So
// it can run again after topics.txt or overrides.txt changed: delete the file whose bodies nobody has written yet.
// -n only reports. -externals lists what the checker calls in other Go packages and whether we have it.
// -plan shows for each parcel of work what is left to do.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

const module = "github.com/microsoft/TypeScript/tsc/internal/"

// fn is a Go function that may become a Blood function.
type fn struct {
	name     string // "Checker.getTypeOfSymbol", "isThislessType", "pseudochecker.PseudoChecker.typeFromProperty"
	recv     string // "Checker", or "" for a function
	pkg      string // "checker"
	file     string
	from, to int
	decl     *ast.FuncDecl
	obj      *types.Func
	info     *types.Info
	uses     map[types.Object]bool
	skip     string // why there is no Blood function
	home     string // the Blood function that already does it
	writes   bool   // needs `mut c`
	overlay  bool   // makes nodes: needs `mut o`
	why      string // why it writes: for people who ask
	bad      []string
}

type rng struct {
	file     string
	from, to int
	out      string
}

var (
	fset      *token.FileSet
	fns       []*fn
	byObj     = map[types.Object]*fn{}
	typeMap   = map[string]string{}
	overrides = map[string]map[string]string{}
	coreTypes = map[string]bool{}
	existing  = map[string]string{} // "Checker.x" or "x" -> file
	bloodSig  = map[string]string{} // the same -> its line
	keywords  = map[string]string{}
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "skeleton:", err)
		os.Exit(1)
	}
}

func snake(s string) string {
	s = strings.ReplaceAll(s, "JSDoc", "Jsdoc")
	s = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`).ReplaceAllString(s, "${1}_${2}")
	s = regexp.MustCompile(`([a-z0-9])([A-Z])`).ReplaceAllString(s, "${1}_${2}")
	return strings.ToLower(s)
}

// lines of a file without comments and blanks.
func lines(path string) []string {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	var out []string
	for sc := bufio.NewScanner(f); sc.Scan(); {
		l := sc.Text()
		if i := strings.Index(l, "#"); i >= 0 {
			l = l[:i]
		}
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return out
}

var plan = flag.Bool("plan", false, "the parcels of parcels.txt: size, what is left to do, calls into others")

func main() {
	dry := flag.Bool("n", false, "only report")
	externals := flag.Bool("externals", false, "list what the checker calls in other packages")
	why := flag.String("why", "", "why a function needs `mut c`")
	review := flag.Bool("review", false, "list the functions that core has, both signatures, and lists that Go changes in place")
	flag.Parse()
	root, err := filepath.Abs("../..")
	check(err)
	readTables(root)
	ps := load(filepath.Join(root, ".ref/typescript/tsc"))
	collect(ps)
	reach(ps)
	needs()
	if *why != "" {
		explain(*why)
		return
	}
	if *externals {
		listExternals(ps, root)
		return
	}
	if *review {
		listReview()
		return
	}
	write(root, *dry || *plan)
	if *plan {
		listPlan(root)
	}
}

func readTables(root string) {
	for _, l := range lines("types.txt") {
		k, v, _ := strings.Cut(l, " = ")
		typeMap[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	for _, l := range lines("overrides.txt") {
		f := strings.Fields(l)
		if overrides[f[0]] == nil {
			overrides[f[0]] = map[string]string{}
		}
		overrides[f[0]][f[1]] = strings.TrimSpace(strings.Join(f[2:], " "))
	}
	for _, k := range strings.Fields("as assert break catch const continue defer dyn else enum fail fails false fn for from if impl in is let loop match move mut namespace needs pub priv provide requires ensures return self struct test trait true try type use view where while with async await spawn yield import export extern unsafe static ref buf str") {
		keywords[k] = k + "_"
	}
	keywords["type"], keywords["from"], keywords["str"] = "t", "from_", "text"
	def := regexp.MustCompile(`(?m)^(?:pub |priv )?fn ([A-Za-z_][\w.]*).*`)
	typ := regexp.MustCompile(`(?m)^pub (?:struct|enum) (\w+)`)
	check(filepath.Walk(filepath.Join(root, "check"), func(path string, st os.FileInfo, err error) error {
		if err != nil || !strings.HasSuffix(path, ".blood") {
			return err
		}
		b, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		for _, m := range def.FindAllSubmatch(b, -1) {
			existing[string(m[1])] = rel
			bloodSig[string(m[1])] = string(m[0])
		}
		for _, m := range typ.FindAllSubmatch(b, -1) {
			coreTypes[string(m[1])] = true
		}
		return err
	}))
}

func load(dir string) []*packages.Package {
	cfg := &packages.Config{Dir: dir, Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
		packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps | packages.NeedImports}
	ps, err := packages.Load(cfg, "./internal/...", "./cmd/...")
	check(err)
	fset = ps[0].Fset
	return ps
}

func short(p *types.Package) string { return strings.TrimPrefix(p.Path(), module) }

func ours(pkg string) bool {
	return pkg == "checker" || pkg == "evaluator" || pkg == "pseudochecker" || pkg == "nodebuilder"
}

func recvName(f *types.Func) string {
	r := f.Type().(*types.Signature).Recv()
	if r == nil {
		return ""
	}
	t := r.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Name()
	}
	return "?"
}

func collect(ps []*packages.Package) {
	for _, p := range ps {
		pkg := short(p.Types)
		if !ours(pkg) && pkg != "binder" {
			continue
		}
		for _, file := range p.Syntax {
			// Of the binder only the resolvers, which call back into the checker all the time.
			if name := filepath.Base(fset.Position(file.Pos()).Filename); pkg == "binder" && name != "nameresolver.go" && name != "referenceresolver.go" {
				continue
			}
			for _, d := range file.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				obj := p.TypesInfo.Defs[fd.Name].(*types.Func)
				pos, end := fset.Position(fd.Pos()), fset.Position(fd.End())
				f := &fn{pkg: short(p.Types), recv: recvName(obj), file: filepath.Base(pos.Filename), from: pos.Line, to: end.Line,
					decl: fd, obj: obj, info: p.TypesInfo, uses: map[types.Object]bool{}}
				f.name = fd.Name.Name
				if f.recv != "" {
					f.name = f.recv + "." + f.name
				}
				if f.pkg != "checker" {
					f.name = f.pkg + "." + f.name
				}
				if pkg == "binder" {
					f.skip = "the package bind has the resolvers, see name_resolver.blood"
				}
				fns = append(fns, f)
				byObj[obj] = f
				ast.Inspect(fd, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if o := origin(p.TypesInfo.Uses[id]); o != nil {
							f.uses[o] = true
						}
					}
					return true
				})
			}
		}
	}
	sort.Slice(fns, func(i, j int) bool {
		if fns[i].file != fns[j].file {
			return fns[i].file < fns[j].file
		}
		return fns[i].from < fns[j].from
	})
}

func origin(o types.Object) types.Object {
	if f, ok := o.(*types.Func); ok {
		return f.Origin()
	}
	return o
}

// These packages only serve editors and the API; what only they call isn't needed for `tsc`.
var editor = regexp.MustCompile(`^(ls|lsp|api|project|fourslash|format|autoimport|astnav|ipc|jsonrpc|contentmapper)(/|$)`)

// reach marks what `tsc` and the baselines never call.
func reach(ps []*packages.Package) {
	alive := map[*fn]bool{}
	var todo []*fn
	add := func(f *fn) {
		if f != nil && !alive[f] {
			alive[f] = true
			todo = append(todo, f)
		}
	}
	// A call through an interface reaches every method of that name.
	byName := map[string][]*fn{}
	for _, f := range fns {
		if f.recv != "" {
			byName[f.decl.Name.Name] = append(byName[f.decl.Name.Name], f)
		}
	}
	use := func(o types.Object) {
		o = origin(o)
		add(byObj[o])
		if m, ok := o.(*types.Func); ok && byObj[o] == nil {
			if r := m.Type().(*types.Signature).Recv(); r != nil && types.IsInterface(r.Type()) && m.Pkg() != nil {
				if s := short(m.Pkg()); s == "printer" || s == "binder" || ours(s) || s == "compiler" {
					for _, f := range byName[m.Name()] {
						add(f)
					}
				}
			}
		}
	}
	for _, p := range ps {
		s := short(p.Types)
		if ours(s) {
			// Package variables.
			for _, file := range p.Syntax {
				for _, d := range file.Decls {
					if g, ok := d.(*ast.GenDecl); ok {
						ast.Inspect(g, func(n ast.Node) bool {
							if id, ok := n.(*ast.Ident); ok {
								use(p.TypesInfo.Uses[id])
							}
							return true
						})
					}
				}
			}
			continue
		}
		if editor.MatchString(s) {
			continue
		}
		for _, o := range p.TypesInfo.Uses {
			if o != nil && o.Pkg() != nil {
				use(o)
			}
		}
	}
	for len(todo) > 0 {
		f := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for o := range f.uses {
			use(o)
		}
	}
	for _, f := range fns {
		if !alive[f] {
			f.skip = "only the language service or the API calls it"
		}
	}
	for _, f := range fns {
		get := func(k string) (string, bool) {
			if v, ok := overrides[f.name][k]; ok {
				return v, true
			}
			for _, p := range []string{f.recv + ".*", f.pkg + "/" + f.file, f.file} {
				if v, ok := overrides[p][k]; ok {
					return v, true
				}
			}
			return "", false
		}
		if v, ok := get("keep"); ok {
			f.skip = v
			f.skip = ""
		}
		if v, ok := get("skip"); ok {
			f.skip = v
		}
		if v, ok := get("is"); ok {
			f.home = v
		}
	}
	// `GetX(...) { return c.getX(...) }` is getX.
	named := map[string]*fn{}
	for _, f := range fns {
		named[f.name] = f
	}
	for _, f := range fns {
		n := f.decl.Name.Name
		if f.skip != "" || !ast.IsExported(n) || f.recv != "Checker" || len(f.decl.Body.List) != 1 {
			continue
		}
		g := named["Checker."+strings.ToLower(n[:1])+n[1:]]
		if g == nil {
			g = named[strings.ToLower(n[:1])+n[1:]]
		}
		if g != nil && f.uses[g.obj] && f.obj.Type().(*types.Signature).Params().Len() == g.obj.Type().(*types.Signature).Params().Len() {
			f.skip = "a public name of the function that has it with a small letter"
		}
	}
}

// Go functions of other packages that we may call without changing anything of the checker.
var harmless = regexp.MustCompile(`^(ast|core|scanner|binder|tspath|stringutil|strings|slices|maps|debug|jsnum|modulespecifiers|cmp|math|unicode|utf8|strconv|outputpaths|collections|diagnostics|module|sync/atomic|parser|printer|fmt|evaluator|pseudochecker|nodebuilder)$`)

// Methods of other packages that change their receiver.
var changing = regexp.MustCompile(`^(Set|Add|Append|Clear|Delete|Ensure|Insert|Push|Put|Remove|Store)($|[A-Z])`)

// needs finds which functions write to the checker (or may append to its pools) and which make nodes. Everything that
// isn't seen to be read-only counts as writing: a body can relax `mut c` to `c` later without touching a caller.
func needs() {
	for _, f := range fns {
		if strings.HasSuffix(f.skip, "has the accessors") && !changes.MatchString(f.name) {
			f.uses = nil
			continue
		}
		if f.why = writesItself(f); f.why != "" {
			f.writes = true
		}
		// What core has, with another way to write it.
		n := f.home
		if n == "" && f.recv == "Checker" {
			n = "Checker." + snake(f.decl.Name.Name)
		}
		if strings.HasPrefix(existing[n], "check/core") && f.why == "" && strings.Contains(bloodSig[n], "mut c: Checker") {
			f.why, f.writes = "core has it with `mut c`", true
		}
		f.overlay = f.recv == "NodeBuilder" || f.recv == "NodeBuilderImpl" && usesFactory(f)
	}
	for again := true; again; {
		again = false
		for _, f := range fns {
			for o := range f.uses {
				g := byObj[o]
				if g == nil || g == f {
					continue
				}
				if g.writes && !f.writes {
					f.writes, f.why, again = true, "calls "+g.name, true
				}
				if g.overlay && !f.overlay && (f.recv == "NodeBuilderImpl" || f.recv == "NodeBuilder") {
					f.overlay, again = true, true
				}
			}
		}
	}
}

// The accessors that change something; all others are written by hand and take `c`.
var changes = regexp.MustCompile(`\.set|\.ensure|\.Distributed$`)

func usesFactory(f *fn) bool {
	found := false
	ast.Inspect(f.decl, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == "b" && (s.Sel.Name == "f" || s.Sel.Name == "e") {
				found = true
			}
		}
		return true
	})
	return found
}

func writesItself(f *fn) string {
	why := ""
	locals := map[types.Object]bool{}
	mark := func(n ast.Node, s string) {
		if why == "" {
			why = fmt.Sprintf("%s (line %d)", s, fset.Position(n.Pos()).Line)
		}
	}
	sig := f.obj.Type().(*types.Signature)
	for i := range sig.Params().Len() {
		switch t := sig.Params().At(i).Type().Underlying().(type) {
		case *types.Signature:
			mark(f.decl, "takes a function")
		case *types.Slice, *types.Pointer, *types.Map:
			_ = t
		}
	}
	for i := range sig.Results().Len() {
		if _, ok := sig.Results().At(i).Type().Underlying().(*types.Signature); ok {
			mark(f.decl, "returns a function")
		}
	}
	// A local that isn't a pointer may be written.
	written := func(e ast.Expr) {
		for {
			switch x := e.(type) {
			case *ast.ParenExpr:
				e = x.X
				continue
			case *ast.IndexExpr:
				if _, ok := f.info.TypeOf(x.X).Underlying().(*types.Array); ok {
					e = x.X
					continue
				}
				if id, ok := x.X.(*ast.Ident); ok && locals[f.info.ObjectOf(id)] {
					return
				}
				mark(x, "writes an element")
			case *ast.StarExpr:
				mark(x, "writes through a pointer")
			case *ast.SelectorExpr:
				if _, ok := f.info.TypeOf(x.X).Underlying().(*types.Pointer); ok {
					mark(x, "writes "+types.ExprString(x))
					return
				}
				e = x.X
				continue
			}
			return
		}
	}
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if x.Tok == token.DEFINE {
					if id, ok := l.(*ast.Ident); ok && f.info.Defs[id] != nil {
						locals[f.info.Defs[id]] = true
					}
				} else {
					written(l)
				}
			}
			if x.Tok == token.ADD_ASSIGN && isString(f.info.TypeOf(x.Lhs[0])) {
				mark(x, "joins texts")
			}
		case *ast.IncDecStmt:
			written(x.X)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				mark(x, "takes an address")
			}
		case *ast.BinaryExpr:
			if x.Op == token.ADD && isString(f.info.TypeOf(x)) && f.info.Types[x].Value == nil {
				mark(x, "joins texts")
			}
		case *ast.CompositeLit:
			if _, ok := f.info.TypeOf(x).Underlying().(*types.Slice); ok {
				mark(x, "makes a list")
			}
		case *ast.GoStmt, *ast.SendStmt:
			mark(x, "starts something")
		case *ast.CallExpr:
			if tv := f.info.Types[x.Fun]; tv.IsType() {
				return true
			}
			var o types.Object
			switch g := ast.Unparen(x.Fun).(type) {
			case *ast.Ident:
				o = f.info.Uses[g]
			case *ast.SelectorExpr:
				o = f.info.Uses[g.Sel]
			case *ast.IndexExpr:
				if s, ok := g.X.(*ast.SelectorExpr); ok {
					o = f.info.Uses[s.Sel]
				} else if s, ok := g.X.(*ast.Ident); ok {
					o = f.info.Uses[s]
				}
			case *ast.FuncLit:
				return true
			}
			o = origin(o)
			switch g := o.(type) {
			case *types.Builtin:
				if g.Name() == "append" || g.Name() == "make" || g.Name() == "new" || g.Name() == "delete" || g.Name() == "clear" || g.Name() == "copy" {
					mark(x, g.Name())
				}
			case *types.Func:
				if byObj[g] != nil {
					return true
				}
				pkg := ""
				if g.Pkg() != nil {
					pkg = short(g.Pkg())
				}
				r := recvName(g)
				if r == "LinkStore" && (g.Name() == "Get" || g.Name() == "TryGet" || g.Name() == "Has") {
					return true
				}
				if pkg == "checker" && types.IsInterface(g.Type().(*types.Signature).Recv().Type()) {
					// The program, a type's data: these answer.
					if r == "Program" || r == "Host" || r == "TypeData" {
						return true
					}
				}
				if s, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && r != "" && changing.MatchString(g.Name()) {
					if id, ok := s.X.(*ast.Ident); !ok || !locals[f.info.ObjectOf(id)] || pkg == "ast" {
						mark(x, "calls "+r+"."+g.Name())
						return true
					}
				}
				if !harmless.MatchString(pkg) || r == "NodeFactory" || r == "LinkStore" || r == "Arena" || r == "EmitContext" {
					mark(x, "calls "+pkg+"."+g.Name())
					return true
				}
				for i := range g.Type().(*types.Signature).Results().Len() {
					t := f.info.TypeOf(x)
					if tu, ok := t.(*types.Tuple); ok {
						t = tu.At(i).Type()
					}
					if _, ok := t.Underlying().(*types.Slice); ok && !(pkg == "ast" && r != "") {
						mark(x, "gets a new list from "+pkg+"."+g.Name())
					}
					if isString(t) && !(pkg == "ast" && r != "") {
						mark(x, "gets a new text from "+pkg+"."+g.Name())
					}
				}
			case *types.Var, nil:
				if g != nil && g.Name() == "compareSymbols" {
					// The field exists so that the closure is made once: compareSymbolsWorker, which only reads.
					return true
				}
				mark(x, "calls a function value")
			}
		}
		return true
	})
	return why
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func explain(name string) {
	for _, f := range fns {
		if f.name == name || f.recv == "Checker" && f.decl.Name.Name == name {
			for f != nil {
				fmt.Printf("%s:%d %s: %s\n", f.file, f.from, f.name, f.why)
				next, _ := strings.CutPrefix(f.why, "calls ")
				var g *fn
				for _, h := range fns {
					if h.name == next {
						g = h
					}
				}
				f = g
			}
			return
		}
	}
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	check(err)
	return n
}
