package testrunner

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

func bindings(r *record, f *ast.SourceFile, tree *nodes) {
	r.json("symbolCount", f.SymbolCount)
	var symbols numbering[*ast.Symbol]
	var flows numbering[*ast.FlowNode]
	// getDeclarationName embeds process-wide IDs in these two internal
	// names. Substitute the same references in this file's numbering.
	name := func(key string, s *ast.Symbol) string {
		switch {
		case strings.HasPrefix(key, ast.InternalSymbolNamePrefix+"#"):
			_, description, _ := strings.Cut(key, "@")
			class := ast.GetContainingClass(s.Declarations()[0])
			return fmt.Sprintf("%s#%d@%s", ast.InternalSymbolNamePrefix, symbols.id(class.Symbol()), description)
		case strings.HasPrefix(key, ast.InternalSymbolNamePrefix+"\""):
			if at := strings.LastIndex(key, "\"pattern@"); at >= 0 {
				attrs := s.Declarations()[0].AsModuleDeclaration().Attributes
				return fmt.Sprintf("%s\"pattern@%d", key[:at], tree.id(attrs))
			}
		}
		return key
	}
	table := func(kind string, owner int, table ast.SymbolTable) {
		if table == nil {
			return
		}
		r.field("table", fmt.Sprintf("%s %d %d", kind, owner, table.Len()))
		for key, s := range table.All() {
			r.field("entry", fmt.Sprintf("%d\n%s", symbols.id(s), name(key, s)))
		}
	}
	// The symbol and flow queues double as visited sets. A reference always
	// assigns its ID before following any edges, including back edges.
	treeSize := len(tree.items)
	for i, n := range tree.items {
		id := i + 1
		if s, local := n.Symbol(), n.LocalSymbol(); s != nil || local != nil {
			r.field("declaration", fmt.Sprintf("%d %d %d", id, symbols.id(s), symbols.id(local)))
		}
		if data := n.LocalsContainerData(); data != nil {
			r.field("container", fmt.Sprintf("%d %d", id, tree.id(data.NextContainer)))
			table("locals", id, data.Locals)
		}
		root := func(role string, flow *ast.FlowNode) {
			if flow != nil {
				r.field("flowRoot", fmt.Sprintf("%d %s %d", id, role, flows.id(flow)))
			}
		}
		if data := n.FlowNodeData(); data != nil {
			root("node", data.FlowNode)
		}
		if data := n.BodyData(); data != nil {
			root("end", data.EndFlowNode)
		}
		if data := n.CaseOrDefaultClauseData(); data != nil {
			root("fallthrough", data.FallthroughFlowNode)
		}
		switch n.Kind {
		case ast.KindFunctionDeclaration:
			root("return", n.AsFunctionDeclaration().ReturnFlowNode)
		case ast.KindFunctionExpression:
			root("return", n.AsFunctionExpression().ReturnFlowNode)
		case ast.KindConstructor:
			root("return", n.AsConstructorDeclaration().ReturnFlowNode)
		case ast.KindClassStaticBlockDeclaration:
			root("return", n.AsClassStaticBlockDeclaration().ReturnFlowNode)
		}
	}
	table("globalExports", 1, f.GlobalExports)
	for _, m := range f.PatternAmbientModules {
		r.field("pattern", fmt.Sprintf("%d %d\n%s", symbols.id(m.Symbol), m.Pattern.StarIndex, m.Pattern.Text))
	}
	for i := 0; i < len(symbols.items); i++ {
		s := symbols.items[i]
		var row strings.Builder
		fmt.Fprintf(&row, "%d %d %d %d %d %t", i+1, s.Flags(), symbols.id(s.Parent()), symbols.id(s.ExportSymbol()), tree.id(s.ValueDeclaration()), s.Flags()&ast.SymbolFlagsConstEnumOnlyModule != 0)
		for _, decl := range s.Declarations() {
			fmt.Fprintf(&row, " %d", tree.id(decl))
		}
		fmt.Fprintf(&row, "\n%s", name(s.Name(), s))
		r.field("symbol", row.String())
		table("exports", i+1, s.Exports())
		table("members", i+1, s.Members())
	}
	for i := 0; i < len(flows.items); i++ {
		flow := flows.items[i]
		var row strings.Builder
		fmt.Fprintf(&row, "%d %d %d", i+1, flow.Flags, flows.id(flow.Antecedent))
		list := flow.Antecedents
		switch {
		case flow.Flags&ast.FlowFlagsSwitchClause != 0:
			data := flow.Node.AsFlowSwitchClauseData()
			fmt.Fprintf(&row, " switch %d %d %d", tree.id(data.SwitchStatement), data.ClauseStart, data.ClauseEnd)
		case flow.Flags&ast.FlowFlagsReduceLabel != 0:
			data := flow.Node.AsFlowReduceLabelData()
			fmt.Fprintf(&row, " reduce %d", flows.id(data.Target))
			list = data.Antecedents
		default:
			fmt.Fprintf(&row, " node %d", tree.id(flow.Node))
		}
		for ; list != nil; list = list.Next {
			fmt.Fprintf(&row, " %d", flows.id(list.Flow))
		}
		r.field("flow", row.String())
	}
	// Reparsed and synthetic declarations can be absent from the syntax walk.
	for i, n := range tree.items[treeSize:] {
		r.field("extraNode", fmt.Sprintf("%d %s %d %d %d", treeSize+i+1, kindName(n.Kind), n.Pos(), n.End(), n.Flags))
	}
}
