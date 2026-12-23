package main

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
)

// A transformer without a meaning, that uses the emit context, the factory, the helpers and the visitor's hooks wherever it can.
// stress.blood does the same step by step.
type stress struct {
	ec    *printer.EmitContext
	f     *printer.NodeFactory
	v     *ast.NodeVisitor
	count int
}

var stressFlags = []printer.EmitFlags{
	printer.EFNoLeadingSourceMap, printer.EFNoTrailingSourceMap, printer.EFNoNestedSourceMaps, printer.EFNoTokenLeadingSourceMaps,
	printer.EFNoTokenTrailingSourceMaps, printer.EFNoLeadingComments, printer.EFNoTrailingComments, printer.EFNoNestedComments,
	printer.EFSingleLine, printer.EFMultiLine, printer.EFIndented, printer.EFNoIndentation, printer.EFReuseTempVariableScope,
	printer.EFNoAsciiEscaping, printer.EFStartOnNewLine, printer.EFIndirectCall, printer.EFNoComments, printer.EFNoSourceMap,
}

func stressFile(ec *printer.EmitContext, file *ast.SourceFile) *ast.SourceFile {
	s := &stress{ec: ec, f: ec.Factory}
	s.v = ec.NewNodeVisitor(s.visit)
	result := s.v.VisitSourceFile(file)
	ec.AddEmitHelper(result.AsNode(), ec.ReadEmitHelpers()...)
	return result
}

func (s *stress) list(nodes ...*ast.Node) *ast.NodeList { return s.f.NewNodeList(nodes) }
func (s *stress) hoisted() *ast.Node {
	t := s.f.NewTempVariable()
	s.ec.AddVariableDeclaration(t)
	return t
}

func (s *stress) visit(n *ast.Node) *ast.Node {
	s.count++
	turn := s.count
	u := s.v.VisitEachChild(n)
	ec, f := s.ec, s.f
	if turn%7 == 0 {
		ec.AddEmitFlags(u, stressFlags[turn/7%len(stressFlags)])
	}
	switch n.Kind {
	case ast.KindCallExpression:
		if k := n.Expression().Kind; k == ast.KindSuperKeyword || k == ast.KindImportKeyword {
			return u
		}
		t := s.hoisted()
		return f.NewCommaExpression(f.NewAssignmentExpression(t, u), t)
	case ast.KindElementAccessExpression:
		l := f.NewUniqueName("lex")
		ec.AddLexicalDeclaration(l)
		result := f.NewAssignmentExpression(l, u)
		ec.AddSyntheticTrailingComment(result, ast.KindMultiLineCommentTrivia, "lex", false)
		return result
	case ast.KindPropertyAccessExpression:
		if ast.IsPrivateIdentifier(u.Name()) {
			return f.NewClassPrivateFieldGetHelper(u.Expression(), f.NewGeneratedNameForNode(u.Name()), printer.PrivateIdentifierKindAccessor, f.NewLoopVariable())
		}
	case ast.KindAwaitExpression:
		return f.NewAwaitHelper(u.Expression())
	case ast.KindYieldExpression:
		if star := u.AsYieldExpression().AsteriskToken; star != nil && u.Expression() != nil {
			return f.NewYieldExpression(star, f.NewAsyncDelegatorHelper(f.NewAsyncValuesHelper(u.Expression())))
		}
	case ast.KindTaggedTemplateExpression:
		return f.NewTemplateObjectHelper(u.AsTaggedTemplateExpression().Tag, f.NewArrayLiteralExpression(s.list(f.NewVoidZeroExpression()), false))
	case ast.KindStringLiteral:
		return f.NewStringLiteralFromNode(u)
	case ast.KindFunctionDeclaration:
		if u.Modifiers() == nil && u.Name() != nil {
			ec.AddHoistedFunctionDeclaration(u)
			return nil
		}
	case ast.KindClassDeclaration:
		return f.NewSyntaxList([]*ast.Node{
			u, f.NewExternalModuleExport(f.GetLocalName(n)),
			f.NewExportDefault(f.GetExportNameEx(u, printer.AssignedNameOptions{AllowComments: true, AllowSourceMaps: true})),
		})
	case ast.KindEnumDeclaration:
		ns := f.NewUniqueNameEx("ns", printer.AutoGenerateOptions{Flags: printer.GeneratedIdentifierFlagsOptimistic, Suffix: "$"})
		return f.NewSyntaxList([]*ast.Node{
			u, f.NewExpressionStatement(f.GetNamespaceMemberName(ns, f.GetDeclarationName(u), printer.NameOptions{AllowSourceMaps: true})),
			f.NewExpressionStatement(f.GetExternalModuleOrNamespaceExportName(ns, u, true, false)),
		})
	case ast.KindExpressionStatement:
		if ast.IsStringLiteral(u.Expression()) {
			return u
		}
		switch turn % 4 {
		case 0:
			return f.NewSyntaxList([]*ast.Node{u, f.NewEmptyStatement()})
		case 1:
			return f.NewSyntaxList(ec.EndAndMergeLexicalEnvironment(s.lexical(u)))
		}
	case ast.KindDebuggerStatement, ast.KindEmptyStatement:
		return ec.NewNotEmittedStatement(n)
	case ast.KindForOfStatement:
		init := u.Initializer()
		if ast.IsVariableDeclarationList(init) && len(init.AsVariableDeclarationList().Declarations.Nodes) == 0 {
			return u
		}
		return f.NewSyntaxList([]*ast.Node{f.CreateForOfBindingStatement(init, f.NewLoopVariable()), u})
	case ast.KindLabeledStatement:
		return f.RestoreEnclosingLabel(f.NewBlock(s.list(u.Statement()), true), u.AsLabeledStatement())
	case ast.KindParenthesizedExpression:
		return f.RestoreOuterExpressions(u, f.NewTypeCheck(u.Expression(), "undefined"), ast.OEKAll)
	case ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindNonNullExpression, ast.KindTypeAssertionExpression:
		if turn%2 == 0 {
			return f.RestoreOuterExpressions(u, f.InlineExpressions([]*ast.Node{f.NewThisExpression(), u.Expression()}), ast.OEKTypeAssertions)
		}
		partial := f.NewPartiallyEmittedExpression(u.Expression())
		ec.SetOriginal(partial, n)
		partial.Loc = n.Loc
		return partial
	case ast.KindObjectLiteralExpression:
		if len(u.Properties()) > 2 {
			return f.NewAssignHelper([]*ast.Node{f.NewObjectLiteralExpression(s.list(), true), u}, core.ScriptTargetESNext)
		}
	case ast.KindNewExpression:
		ec.SetSourceMapRange(u, n.Expression().Loc)
		return ec.AddSyntheticLeadingComment(u, ast.KindSingleLineCommentTrivia, "new", true)
	case ast.KindArrowFunction:
		if ast.HasSyntacticModifier(n, ast.ModifierFlagsAsync) && ast.IsBlock(u.Body()) {
			return f.NewAwaiterHelper(turn%2 == 0, nil, nil, u.Body())
		}
		if ast.IsBlock(u.Body()) && turn%3 == 0 {
			return f.NewImmediatelyInvokedArrowFunction(f.EnsureUseStrict(u.Body().Statements()))
		}
	case ast.KindFunctionExpression:
		if u.AsFunctionExpression().AsteriskToken != nil {
			return f.NewAsyncGeneratorHelper(u, turn%2 == 0)
		}
	case ast.KindMethodDeclaration:
		if u.Body() != nil {
			if turn%2 == 0 {
				ec.AddEmitHelper(u.Body(), printer.AsyncSuperHelper)
			} else {
				ec.AddEmitHelper(u.Body(), printer.AdvancedAsyncSuperHelper)
			}
		}
	case ast.KindClassExpression:
		return f.NewSetFunctionNameHelper(u, f.NewPropKeyHelper(f.NewStringLiteral("n", 0)), "get")
	case ast.KindDecorator:
		return f.NewDecorator(f.NewDecorateHelper([]*ast.Node{f.NewParamHelper(u.Expression(), 1, n.Expression().Loc)}, f.NewMetadataHelper("k", f.NewFalseExpression()), f.NewVoidZeroExpression(), f.NewVoidZeroExpression()))
	case ast.KindPropertyAssignment:
		if turn%8 == 0 && u.Initializer() != nil {
			name := u.Name()
			computed := ast.IsComputedPropertyName(name)
			key := name
			if computed {
				key = name.Expression()
			} else if !ast.IsIdentifier(name) {
				computed = true
			}
			context := f.NewESDecorateClassElementContextObject("field", computed, key, turn%3 == 0, turn%3 == 1, turn%16 == 0, turn%5 == 0, f.NewUniqueName("metadata"))
			decorated := f.NewESDecorateHelper(f.NewThisExpression(), f.NewVoidZeroExpression(), f.NewVoidZeroExpression(), context, f.NewESDecorateClassContextObject(f.NewStringLiteral("c", 0), f.NewUniqueName("metadata")), f.NewVoidZeroExpression())
			return f.NewPropertyAssignment(nil, name, nil, nil, f.NewRunInitializersHelper(decorated, u.Initializer(), f.NewObjectDefinePropertyCall(f.NewThisExpression(), f.NewVoidZeroExpression(), f.NewVoidZeroExpression())))
		}
	case ast.KindVariableDeclaration:
		if ast.IsObjectBindingPattern(u.Name()) && u.Initializer() != nil {
			var temps []*ast.Node
			elements := u.Name().AsBindingPattern().Elements.Nodes
			for _, e := range elements {
				if name := ast.TryGetPropertyNameOfBindingOrAssignmentElement(e); name != nil && ast.IsComputedPropertyName(name) {
					temps = append(temps, s.hoisted())
				}
			}
			return f.NewVariableDeclaration(u.Name(), nil, nil, f.NewRestHelper(u.Initializer(), elements, temps, n.Name().Loc))
		}
	case ast.KindBinaryExpression:
		b := u.AsBinaryExpression()
		switch b.OperatorToken.Kind {
		case ast.KindCommaToken:
			return f.InlineExpressions([]*ast.Node{b.Left, b.Right, f.NewThisExpression()})
		case ast.KindPlusEqualsToken:
			return f.NewAssignmentExpression(f.NewAssignmentTargetWrapper(f.NewTempVariable(), b.Left), b.Right)
		case ast.KindInKeyword:
			return f.NewClassPrivateFieldInHelper(f.NewUniqueName("set"), f.NewClassPrivateFieldSetHelper(b.Right, f.NewUniqueName("set"), b.Left, printer.PrivateIdentifierKindMethod, nil))
		case ast.KindAmpersandAmpersandToken:
			return f.NewLogicalORExpression(f.NewLogicalANDExpression(b.Right, f.NewStrictInequalityExpression(b.Left, f.NewTrueExpression())), f.NewThisExpression())
		}
	case ast.KindExportAssignment:
		if !u.AsExportAssignment().IsExportEquals {
			return f.NewExportDefault(f.NewImportStarHelper(f.NewImportDefaultHelper(u.Expression())))
		}
	case ast.KindExportDeclaration:
		if turn%2 == 0 {
			return f.NewSyntaxList([]*ast.Node{u, f.NewExpressionStatement(f.NewExportStarHelper(f.NewThisExpression(), f.NewIdentifier("exports")))})
		}
	case ast.KindRegularExpressionLiteral:
		return f.NewReflectGetCall(u, f.NewStringLiteral("g\u00e9\"", 0), f.NewThisExpression())
	case ast.KindTemplateExpression:
		return f.NewMethodCall(u, f.NewIdentifier("concat"), []*ast.Node{f.NewTrueExpression()})
	case ast.KindConditionalExpression:
		return f.NewFunctionCallCall(u, f.NewThisExpression(), nil)
	case ast.KindDeleteExpression:
		return f.NewGlobalMethodCall("Reflect", "deleteProperty", []*ast.Node{f.NewArraySliceCall(u.Expression(), turn%3), f.NewFunctionBindCall(u.Expression(), f.NewThisExpression(), nil), f.NewReflectSetCall(f.NewThisExpression(), u.Expression(), f.NewTrueExpression(), f.NewIdentifier("receiver"))})
	case ast.KindIfStatement:
		ec.SetTokenSourceMapRange(u, ast.KindElseKeyword, n.Expression().Loc)
	case ast.KindVariableStatement:
		if turn%3 == 0 {
			ec.SetCommentRange(u, n.AsVariableStatement().DeclarationList.Loc)
			ec.AddSyntheticTrailingComment(u, ast.KindSingleLineCommentTrivia, " var", true)
		}
	case ast.KindImportEqualsDeclaration:
		if ref := u.AsImportEqualsDeclaration().ModuleReference; ast.IsEntityName(ref) {
			return f.NewSyntaxList([]*ast.Node{u, f.NewExpressionStatement(f.CreateExpressionFromEntityName(ref))})
		}
	case ast.KindTryStatement:
		env := f.NewUniqueNameEx("env", printer.AutoGenerateOptions{Flags: printer.GeneratedIdentifierFlagsReservedInNestedScopes, Prefix: "$"})
		return f.NewSyntaxList([]*ast.Node{f.NewExpressionStatement(f.NewAddDisposableResourceHelper(env, f.NewVoidZeroExpression(), turn%2 == 0)), u, f.NewExpressionStatement(f.NewDisposeResourcesHelper(env))})
	}
	return u
}

func (s *stress) lexical(u *ast.Node) []*ast.Node {
	s.ec.StartLexicalEnvironment()
	s.ec.AddLexicalDeclaration(s.f.NewUniqueName("inner"))
	return []*ast.Node{u}
}
