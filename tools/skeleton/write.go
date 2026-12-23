package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

func qualify(p *types.Package) string {
	if short(p) == "checker" {
		return ""
	}
	return p.Name()
}

// bloodType maps a Go type; `at` is param or result.
func bloodType(t types.Type, at string) (string, bool) {
	name := types.TypeString(t, qualify)
	if v, ok := typeMap[at+" "+name]; ok {
		return v, true
	}
	if v, ok := typeMap[name]; ok {
		return v, true
	}
	switch x := t.(type) {
	case *types.Pointer:
		if n, ok := types.Unalias(x.Elem()).(*types.Named); ok {
			if coreTypes[n.Obj().Name()] {
				return n.Obj().Name(), true
			}
			// Every kind of node is a node.
			if n.Obj().Pkg() != nil && short(n.Obj().Pkg()) == "ast" {
				return "ast.Node", true
			}
		}
	case *types.Alias:
		if coreTypes[x.Obj().Name()] {
			return x.Obj().Name(), true
		}
		return bloodType(types.Unalias(x), at)
	case *types.Named:
		if coreTypes[x.Obj().Name()] {
			return x.Obj().Name(), true
		}
		if b, ok := x.Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			return "u32", true
		}
	case *types.Slice:
		if e, ok := bloodType(x.Elem(), at); ok {
			if l, ok := typeMap["[]"+e]; ok {
				return l, true
			}
		}
	case *types.Signature:
		var ps []string
		for i := range x.Params().Len() {
			p, ok := bloodType(x.Params().At(i).Type(), "param")
			if !ok {
				return "", false
			}
			ps = append(ps, p)
		}
		r := "()"
		if x.Results().Len() == 1 {
			var ok bool
			if r, ok = bloodType(x.Results().At(0).Type(), "result"); !ok {
				return "", false
			}
		} else if x.Results().Len() > 1 {
			return "", false
		}
		if len(ps) > 0 && ps[0] == "Checker" {
			ps = ps[1:]
		}
		return "(" + strings.Join(append([]string{"mut Checker", "ast.Program"}, ps...), ", ") + ") -> " + r, true
	}
	return "", false
}

func paramName(s string) string {
	if s == "" || s == "_" {
		return "_unused"
	}
	s = snake(s)
	if k, ok := keywords[s]; ok {
		return k
	}
	switch s {
	case "c", "p", "o": // the checker, the program, the overlay
		return s + "_"
	case "base", "diag", "ast", "syntax": // the packages
		return s + "_"
	}
	return s
}

// signed tells which ints may be negative: compared with or given a negative number, or counted down.
var signed = map[types.Object]bool{}
var signedResult = map[*fn]bool{}

func negative(info *types.Info, e ast.Expr) bool {
	if u, ok := ast.Unparen(e).(*ast.UnaryExpr); ok && u.Op == token.SUB {
		return true
	}
	if c, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		if o := callee(info, c); o != nil && byObj[o] != nil {
			return signedResult[byObj[o]]
		} else if f, ok := o.(*types.Func); ok && strings.Contains(f.Name(), "Index") {
			return true
		}
	}
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		return signed[info.ObjectOf(id)]
	}
	return false
}

func callee(info *types.Info, c *ast.CallExpr) types.Object {
	switch g := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		return origin(info.Uses[g])
	case *ast.SelectorExpr:
		return origin(info.Uses[g.Sel])
	}
	return nil
}

func findSigned() {
	isInt := func(t types.Type) bool { return t != nil && types.Identical(t, types.Typ[types.Int]) }
	mark := func(o types.Object) bool {
		if o == nil || signed[o] || !isInt(o.Type()) {
			return false
		}
		signed[o] = true
		return true
	}
	for again := true; again; {
		again = false
		for _, f := range fns {
			if f.decl.Body == nil {
				continue
			}
			ast.Inspect(f.decl.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BinaryExpr:
					id, ok := x.X.(*ast.Ident)
					lit, isLit := x.Y.(*ast.BasicLit)
					if ok && (negative(f.info, x.Y) || isLit && lit.Value == "0" && (x.Op == token.LSS || x.Op == token.GEQ)) {
						again = mark(f.info.ObjectOf(id)) || again
					}
				case *ast.AssignStmt:
					if len(x.Lhs) == len(x.Rhs) {
						for i, l := range x.Lhs {
							if id, ok := l.(*ast.Ident); ok && negative(f.info, x.Rhs[i]) {
								again = mark(f.info.ObjectOf(id)) || again
							}
						}
					}
				case *ast.CallExpr:
					o := callee(f.info, x)
					if g := byObj[o]; g != nil {
						ps := g.obj.Type().(*types.Signature).Params()
						for i, a := range x.Args {
							if i < ps.Len() && negative(f.info, a) {
								again = mark(ps.At(i)) || again
							}
						}
					}
				case *ast.ReturnStmt:
					for _, r := range x.Results {
						if negative(f.info, r) && !signedResult[f] && isInt(f.info.TypeOf(r)) {
							signedResult[f] = true
							again = true
						}
					}
				case *ast.FuncLit:
					return false
				}
				return true
			})
		}
	}
}

// receiver prefixes: the functions of these records are methods of Checker that take the record by handle.
var receivers = map[string][2]string{
	"Checker":          {"", ""},
	"Relater":          {"relater_", "r: Relater"},
	"NodeBuilderImpl":  {"nb_", "b: NodeBuilder"},
	"NodeBuilder":      {"node_builder_", "b: NodeBuilder"},
	"EmitResolver":     {"resolver_", ""},
	"PseudoChecker":    {"pseudo_", ""},
	"TupleNormalizer":  {"tuple_normalizer_", "mut n: TupleNormalizer"},
	"WideningContext":  {"widening_context_", "w: WideningContext"},
	"recoveryBoundary": {"nb_", "b: NodeBuilder, bound: RecoveryBoundary"},
	"PseudoType":       {"pseudo_type_", "t: PseudoType"},
	"StructuredType":   {"structured_", "t: ast.Ty"},
	"ObjectType":       {"object_", "t: ast.Ty"},
	"Type":             {"type_", "t: ast.Ty"},
	"MappedType":       {"mapped_", "t: ast.Ty"},
	"IterationTypes":   {"iteration_types_", "t: IterationTypes"},
	"TypeAlias":        {"alias_", "a: TypeAlias"},

	"ObjectLiteralDiscriminator":   {"discriminator_", "d: Discriminator"},
	"SymbolTrackerImpl":            {"symbol_tracker_", "s: SymbolTracker"},
	"externalModuleContainerIndex": {"", ""},

	"NameResolver":      {"name_resolver_", "lookup: NameLookup"},
	"referenceResolver": {"reference_resolver_", ""},
}

// signature gives the Blood name and the signature without body.
func (f *fn) signature() (string, string) {
	o := overrides[f.name]
	name := snake(f.decl.Name.Name)
	sig := f.obj.Type().(*types.Signature)
	prefix, first := "", ""
	if f.recv != "" {
		r, ok := receivers[f.recv]
		if !ok {
			f.bad = append(f.bad, "receiver "+f.recv)
		}
		prefix, first = r[0], r[1]
	}
	name = prefix + name
	if v, ok := o["as"]; ok {
		name = v
	}
	var ps []string
	if first != "" {
		ps = append(ps, first)
	}
	needsChecker := f.recv != ""
	used := map[string]bool{}
	for i := range sig.Params().Len() {
		v := sig.Params().At(i)
		t := v.Type()
		pn := paramName(v.Name())
		if o[v.Name()] == "drop" {
			continue
		}
		if g := types.TypeString(t, qualify); g == "*Checker" || g == "Program" || g == "Host" {
			needsChecker = needsChecker || g == "*Checker"
			continue
		}
		var bt string
		var ok bool
		if bt, ok = o[v.Name()]; !ok {
			bt, ok = bloodType(t, "param")
			if isString(t) && types.Identical(t.Underlying(), types.Typ[types.String]) && !ok {
				bt, ok = "ast.Atom", true
			}
			if types.Identical(t, types.Typ[types.Int]) {
				bt, ok = "u32", true
				if signed[v] {
					bt = "i32"
				}
			}
		}
		if !ok {
			f.bad = append(f.bad, fmt.Sprintf("parameter %s %s", v.Name(), types.TypeString(t, qualify)))
			bt = "?"
		}
		if bt == "drop" {
			continue
		}
		mut := ""
		if s, ok := strings.CutPrefix(bt, "mut "); ok {
			mut, bt = "mut ", s
		}
		if s, ok := strings.CutPrefix(bt, "move "); ok {
			mut, bt = "move ", s
		}
		if used[pn] {
			pn = fmt.Sprintf("%s%d", pn, i+1)
		}
		used[pn] = true
		ps = append(ps, mut+pn+": "+bt)
		if checkerType.MatchString(bt) {
			needsChecker = true
		}
	}
	var rs []string
	for i := range sig.Results().Len() {
		t := sig.Results().At(i).Type()
		key := "->"
		if i > 0 {
			key = fmt.Sprintf("->%d", i+1)
		}
		bt, ok := o[key]
		if !ok {
			bt, ok = bloodType(t, "result")
			if !ok && isString(t) {
				bt, ok = "ast.Atom", true
			}
			if types.Identical(t, types.Typ[types.Int]) {
				bt, ok = "u32", true
				if signedResult[f] {
					bt = "i32"
				}
			}
		}
		if !ok {
			f.bad = append(f.bad, fmt.Sprintf("result %d %s", i+1, types.TypeString(t, qualify)))
			bt = "?"
		}
		if bt == "drop" || bt == "()" {
			continue
		}
		rs = append(rs, bt)
		if checkerType.MatchString(bt) {
			needsChecker = true
		}
	}
	if o["->"] != "" && sig.Results().Len() == 0 {
		rs = append(rs, o["->"])
	}
	if _, ok := o["free"]; ok {
		needsChecker = false
	}
	if _, ok := o["method"]; ok {
		needsChecker = true
	}
	if f.usesChecker() {
		needsChecker = true
	}
	if f.overlay {
		at := 0
		if first != "" {
			at = 1
		}
		ps = append(ps[:at], append([]string{"mut o: emit.EmitContext"}, ps[at:]...)...)
	}
	ps = append([]string{"p: ast.Program"}, ps...)
	if needsChecker {
		mut := ""
		if v, ok := o["self"]; ok {
			f.writes = v == "mut"
		}
		if f.writes {
			mut = "mut "
		}
		ps = append([]string{mut + "c: Checker"}, ps...)
		name = "Checker." + name
	}
	r := ""
	if len(rs) == 1 {
		r = " -> " + rs[0]
	} else if len(rs) > 1 {
		r = " -> (" + strings.Join(rs, ", ") + ")"
	}
	return name, "pub fn " + name + "(" + strings.Join(ps, ", ") + ")" + r
}

// What needs the checker to be read. Atoms do: some belong to the checker.
var checkerType = regexp.MustCompile(`\b(Atom|Value|Args|Ty|Tys|Sym|Syms|Sig|Sigs|Mapper|Table|Text|Atoms|Nodes|Key|TypeAlias|IndexInfo|IndexInfos|TypePredicate|Relater|InferenceContext|InferenceInfo|InferenceInfos|InferenceState|FlowState|Diagnostic|Diagnostics|DiagnosticOutput|NodeBuilder|SymbolTracker|RecoveryBoundary|PseudoType|PseudoTypes|PseudoParameters|WideningContext|EvalResult|Flow)\b|mut Checker`)

func (f *fn) usesChecker() bool {
	for o := range f.uses {
		if g := byObj[o]; g != nil && g != f && g.home == "" && g.skip == "" && !g.isFree() {
			return true
		}
	}
	return false
}

var free = map[*fn]int{}

// isFree tells whether a function has no checker parameter; loops count as free.
func (f *fn) isFree() bool {
	switch free[f] {
	case 1, 2:
		return true
	case 3:
		return false
	}
	free[f] = 1
	n, _ := f.signature()
	if strings.HasPrefix(n, "Checker.") {
		free[f] = 3
		return false
	}
	free[f] = 2
	return true
}

func write(root string, dry bool) {
	findSigned()
	var topics []rng
	var order []string
	out := ""
	title := map[string]string{}
	for _, l := range lines("topics.txt") {
		if !strings.HasPrefix(l, " ") {
			name, about, _ := strings.Cut(l, ": ")
			out = name
			title[out] = about
			order = append(order, out)
			continue
		}
		w := strings.Fields(l)
		r := rng{file: w[0], from: 1, to: 1 << 30, out: out}
		if len(w) > 1 {
			a, b, _ := strings.Cut(w[1], "-")
			r.from, r.to = atoi(a), atoi(b)
		}
		topics = append(topics, r)
	}
	where := func(f *fn) string {
		found := ""
		file := f.file
		if f.pkg != "checker" {
			file = f.pkg + "/" + f.file
		}
		for _, r := range topics {
			if r.file == file && f.from <= r.to && f.to >= r.from {
				if found != "" {
					check(fmt.Errorf("%s:%d %s is in %s and in %s", file, f.from, f.name, found, r.out))
				}
				if f.from < r.from || f.to > r.to {
					check(fmt.Errorf("%s:%d-%d %s is cut by a range of %s", file, f.from, f.to, f.name, r.out))
				}
				found = r.out
			}
		}
		return found
	}
	text := map[string]*strings.Builder{}
	goLines, count := map[string]int{}, map[string]int{}
	names := map[string]*fn{}
	inCore, written, skipped, readers := 0, 0, 0, 0
	reasons := map[string]map[string][]string{}
	bad := 0
	for _, f := range fns {
		if f.skip != "" {
			skipped++
			if reasons[f.skip] == nil {
				reasons[f.skip] = map[string][]string{}
			}
			reasons[f.skip][f.file] = append(reasons[f.skip][f.file], f.decl.Name.Name)
			continue
		}
		if f.home != "" {
			inCore++
			ok := existing[f.home] != "" || existing["Checker."+f.home] != ""
			if !ok && !strings.HasPrefix(f.home, "(") {
				fmt.Printf("%s:%d %s: overrides.txt says it is %s, which isn't there\n", f.file, f.from, f.name, f.home)
				bad++
			}
			continue
		}
		name, sig := f.signature()
		told := map[string]bool{}
		for _, b := range f.bad {
			if told[b] {
				continue
			}
			told[b] = true
			fmt.Printf("%s:%d %s: no Blood type for %s\n", f.file, f.from, f.name, b)
			bad++
		}
		if old := names[name]; old != nil {
			fmt.Printf("%s:%d %s and %s:%d %s would both be %s\n", f.file, f.from, f.name, old.file, old.from, old.name, name)
			bad++
		}
		names[name] = f
		if at := existing[name]; at != "" {
			inCore++
			w := where(f)
			if w != "" {
				goLines[w] += f.to - f.from + 1
				count[w]++
				placed[f] = w
			}
			continue
		}
		w := where(f)
		if w == "" {
			fmt.Printf("%s:%d %s: no topic\n", f.file, f.from, f.name)
			bad++
			continue
		}
		written++
		if strings.Contains(sig, "(c: Checker") {
			readers++
		}
		goLines[w] += f.to - f.from + 1
		count[w]++
		if text[w] == nil {
			text[w] = &strings.Builder{}
		}
		file := f.file
		if f.pkg != "checker" {
			file = f.pkg + "/" + f.file
		}
		goName := ""
		if f.recv != "" && f.recv != "Checker" || !strings.HasSuffix(name, snake(f.decl.Name.Name)) {
			goName = " " + strings.TrimPrefix(f.name, f.pkg+".")
		}
		fmt.Fprintf(text[w], "\n// %s:%d%s\n%s {\n    base.todo(\"check: %s\")\n}\n", file, f.from, goName, sig, strings.TrimPrefix(f.name, "Checker."))
	}
	if bad > 0 {
		check(fmt.Errorf("%d problems", bad))
	}
	if *plan {
		return
	}
	made := 0
	for _, w := range order {
		path := filepath.Join(root, "check", w)
		state := "kept"
		if _, err := os.Stat(path); err == nil {
			if text[w] != nil {
				fmt.Printf("%s exists and lacks:\n%s", w, text[w])
			}
		} else if text[w] != nil {
			state = "new"
			made++
			if !dry {
				s := "/// " + title[w] + "\nnamespace check\n" + text[w].String()
				check(os.WriteFile(path, []byte(s), 0o644))
			}
		}
		fmt.Printf("%-32s %5d lines of Go %4d functions  %s\n", w, goLines[w], count[w], state)
	}
	fmt.Printf("%d functions of Go: %d written now (%d only read the checker), %d were there, %d not needed\n", len(fns), written, readers, inCore, skipped)
	writeSkipped(root, reasons, false)
}

func writeSkipped(root string, reasons map[string]map[string][]string, dry bool) {
	var b strings.Builder
	b.WriteString("Functions of Go that `check` doesn't have, and why. Written by `go run .` in tools/skeleton.\n")
	var rs []string
	for r := range reasons {
		rs = append(rs, r)
	}
	sort.Strings(rs)
	for _, r := range rs {
		n := 0
		var fs []string
		for f, l := range reasons[r] {
			fs = append(fs, f)
			n += len(l)
		}
		sort.Strings(fs)
		fmt.Fprintf(&b, "\n%s (%d):\n", r, n)
		for _, f := range fs {
			fmt.Fprintf(&b, "  %s: %s\n", f, strings.Join(reasons[r][f], ", "))
		}
	}
	if !dry {
		check(os.WriteFile("not_needed.txt", []byte(b.String()), 0o644))
	}
}

// listExternals prints the functions of other Go packages that the needed functions call, with the number of callers,
// and where a Blood function of that name is.
func listExternals(ps []*packages.Package, root string) {
	have := map[string]string{}
	def := regexp.MustCompile(`(?m)^pub fn (?:\w+\.)?(\w+)`)
	for _, d := range []string{"base", "diag", "ast", "syntax"} {
		filepath.Walk(filepath.Join(root, d), func(path string, st os.FileInfo, err error) error {
			if err == nil && strings.HasSuffix(path, ".blood") {
				b, _ := os.ReadFile(path)
				rel, _ := filepath.Rel(root, path)
				for _, m := range def.FindAllSubmatch(b, -1) {
					have[string(m[1])] = rel
				}
			}
			return nil
		})
	}
	callers := map[*types.Func]int{}
	for _, f := range fns {
		if f.skip != "" {
			continue
		}
		for o := range f.uses {
			if g, ok := o.(*types.Func); ok && g.Pkg() != nil && strings.HasPrefix(g.Pkg().Path(), module) && !ours(short(g.Pkg())) {
				callers[g]++
			}
		}
	}
	type row struct {
		pkg, name, at string
		n             int
	}
	var rows []row
	for g, n := range callers {
		name := g.Name()
		if r := recvName(g); r != "" {
			name = r + "." + name
		}
		rows = append(rows, row{short(g.Pkg()), name, have[snake(g.Name())], n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].pkg != rows[j].pkg {
			return rows[i].pkg < rows[j].pkg
		}
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].name < rows[j].name
	})
	for _, r := range rows {
		at := r.at
		if at == "" {
			at = "-"
		}
		fmt.Printf("%s\t%s\t%d\t%s\n", r.pkg, r.name, r.n, at)
	}
}

// listReview prints what a person should look at: a function of core that got the name of another one of Go, and lists
// that Go changes in place, which a run of ours can't show to the caller.
func listReview() {
	findSigned()
	for _, f := range fns {
		if f.skip != "" {
			continue
		}
		name, sig := f.signature()
		if f.home == "" && strings.HasPrefix(existing[name], "check/core") {
			fmt.Printf("%s:%d %s in %s\n    %s\n    %s\n", f.file, f.from, f.name, existing[name], sig, bloodSig[name])
			continue
		}
		if f.home != "" || f.decl.Body == nil {
			continue
		}
		lists := map[types.Object]bool{}
		ps := f.obj.Type().(*types.Signature).Params()
		for i := range ps.Len() {
			if _, ok := ps.At(i).Type().Underlying().(*types.Slice); ok {
				lists[ps.At(i)] = true
			}
		}
		told := map[types.Object]bool{}
		tell := func(e ast.Expr, how string) {
			if id, ok := ast.Unparen(e).(*ast.Ident); ok && lists[f.info.ObjectOf(id)] && !told[f.info.ObjectOf(id)] {
				told[f.info.ObjectOf(id)] = true
				fmt.Printf("%s:%d %s %s the list %s\n    %s\n", f.file, f.from, f.name, how, id.Name, sig)
			}
		}
		ast.Inspect(f.decl.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if ix, ok := l.(*ast.IndexExpr); ok {
						tell(ix.X, "writes into")
					}
				}
			case *ast.CallExpr:
				if s, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) > 0 {
					if strings.HasPrefix(s.Sel.Name, "Sort") || s.Sel.Name == "Delete" || s.Sel.Name == "Insert" || s.Sel.Name == "Reverse" {
						tell(x.Args[0], "sorts or cuts")
					}
				}
			}
			return true
		})
	}
}
