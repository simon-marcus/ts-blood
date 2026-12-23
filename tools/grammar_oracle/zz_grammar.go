// Overlay for Go's package checker: see run.sh. Calls the grammar functions that need no type information
// on every node of a file and returns the diagnostics as text lines.
package checker

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type grammarProgram struct {
	Program
	options *core.CompilerOptions
}

func (p *grammarProgram) Options() *core.CompilerOptions  { return p.options }
func (p *grammarProgram) SourceFiles() []*ast.SourceFile { return nil }
func (p *grammarProgram) BindSourceFiles()                {}

func (p *grammarProgram) GetEmitModuleFormatOfFile(sourceFile ast.HasFileName) core.ModuleKind {
	return ast.GetEmitModuleFormatOfFileWorker(sourceFile.FileName(), p.options, ast.SourceFileMetaData{})
}

func (p *grammarProgram) GetSourceFileMetaData(path tspath.PathKey) ast.SourceFileMetaData {
	return ast.SourceFileMetaData{}
}

func GrammarOptions() *core.CompilerOptions {
	return &core.CompilerOptions{Module: core.ModuleKindESNext}
}

func grammarHasDynamicName(n *ast.Node) bool {
	name := n.Name()
	return name != nil && ast.IsDynamicName(name)
}

func grammarObjectLiteralSafe(n *ast.Node) bool {
	for _, prop := range n.Properties() {
		if prop.Kind == ast.KindSpreadAssignment {
			continue
		}
		name := prop.Name()
		if name != nil && name.Kind == ast.KindComputedPropertyName {
			e := name.Expression()
			if !ast.IsStringOrNumericLiteralLike(e) && !ast.IsSignedNumericLiteral(e) {
				return false
			}
		}
	}
	return true
}

func grammarAmbientInitializerUnsafe(n *ast.Node) bool {
	if n.Flags&ast.NodeFlagsAmbient == 0 {
		return false
	}
	init := n.Initializer()
	return init != nil && (init.Kind == ast.KindPropertyAccessExpression || init.Kind == ast.KindElementAccessExpression)
}

func grammarDrive(c *Checker, n *ast.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case ast.KindVariableStatement:
		if !c.checkGrammarModifiers(n) && !c.checkGrammarVariableDeclarationList(n.AsVariableStatement().DeclarationList.AsVariableDeclarationList()) {
			c.checkGrammarForDisallowedBlockScopedVariableStatement(n.AsVariableStatement())
		}
	case ast.KindVariableDeclaration:
		if !grammarAmbientInitializerUnsafe(n) {
			c.checkGrammarVariableDeclaration(n.AsVariableDeclaration())
		}
	case ast.KindParameter, ast.KindTypeParameter, ast.KindEnumDeclaration,
		ast.KindTypeAliasDeclaration, ast.KindClassStaticBlockDeclaration, ast.KindIndexSignature:
		c.checkGrammarModifiers(n)
	case ast.KindModuleDeclaration:
		var message *diagnostics.Message
		if ast.IsAmbientModule(n) {
			message = diagnostics.An_ambient_module_declaration_is_only_allowed_at_the_top_level_in_a_file
		} else {
			message = diagnostics.A_namespace_declaration_is_only_allowed_at_the_top_level_of_a_namespace_or_module
		}
		if !c.checkGrammarModuleElementContext(n, message) {
			c.checkGrammarModifiers(n)
			if attrs := n.AsModuleDeclaration().Attributes; attrs != nil {
				c.checkGrammarImportAttributesType(attrs.AsTypeLiteralNode())
			}
		}
	case ast.KindBindingElement:
		c.checkGrammarBindingElement(n.AsBindingElement())
	case ast.KindFunctionDeclaration:
		c.checkGrammarFunctionLikeDeclaration(n)
		c.checkGrammarForGenerator(n)
	case ast.KindFunctionExpression:
		if !c.checkGrammarFunctionLikeDeclaration(n) {
			c.checkGrammarForGenerator(n)
		}
	case ast.KindArrowFunction, ast.KindFunctionType, ast.KindCallSignature, ast.KindConstructSignature:
		c.checkGrammarFunctionLikeDeclaration(n)
	case ast.KindConstructor:
		if !c.checkGrammarFunctionLikeDeclaration(n) {
			if !c.checkGrammarConstructorTypeParameters(n.AsConstructorDeclaration()) {
				c.checkGrammarConstructorTypeAnnotation(n.AsConstructorDeclaration())
			}
		}
	case ast.KindMethodDeclaration, ast.KindMethodSignature:
		if grammarHasDynamicName(n) {
			c.checkGrammarFunctionLikeDeclaration(n)
		} else if !c.checkGrammarMethod(n) && n.Name() != nil {
			c.checkGrammarComputedPropertyName(n.Name())
		}
	case ast.KindGetAccessor, ast.KindSetAccessor:
		if grammarHasDynamicName(n) {
			c.checkGrammarFunctionLikeDeclaration(n)
			c.checkGrammarAccessor(n)
		} else if !c.checkGrammarFunctionLikeDeclaration(n) && !c.checkGrammarAccessor(n) && n.Name() != nil {
			c.checkGrammarComputedPropertyName(n.Name())
		}
	case ast.KindPropertyDeclaration, ast.KindPropertySignature:
		if grammarHasDynamicName(n) || grammarAmbientInitializerUnsafe(n) {
			c.checkGrammarModifiers(n)
		} else if !c.checkGrammarModifiers(n) && !c.checkGrammarProperty(n) && n.Name() != nil {
			c.checkGrammarComputedPropertyName(n.Name())
		}
	case ast.KindClassDeclaration, ast.KindClassExpression:
		c.checkGrammarClassLikeDeclaration(n)
	case ast.KindInterfaceDeclaration:
		if !c.checkGrammarModifiers(n) {
			c.checkGrammarInterfaceDeclaration(n.AsInterfaceDeclaration())
		}
	case ast.KindImportDeclaration, ast.KindJSImportDeclaration, ast.KindImportEqualsDeclaration:
		var message *diagnostics.Message
		if n.Flags&ast.NodeFlagsJavaScriptFile != 0 {
			message = diagnostics.An_import_declaration_can_only_be_used_at_the_top_level_of_a_module
		} else {
			message = diagnostics.An_import_declaration_can_only_be_used_at_the_top_level_of_a_namespace_or_module
		}
		if !c.checkGrammarModuleElementContext(n, message) {
			c.checkGrammarModifiers(n)
			if n.Kind != ast.KindImportEqualsDeclaration {
				if attrs := ast.GetImportAttributes(n); attrs != nil {
					c.checkGrammarImportAttributeValues(attrs.AsImportAttributes())
				}
			}
		}
	case ast.KindExportDeclaration:
		var message *diagnostics.Message
		if n.Flags&ast.NodeFlagsJavaScriptFile != 0 {
			message = diagnostics.An_export_declaration_can_only_be_used_at_the_top_level_of_a_module
		} else {
			message = diagnostics.An_export_declaration_can_only_be_used_at_the_top_level_of_a_namespace_or_module
		}
		if !c.checkGrammarModuleElementContext(n, message) {
			c.checkGrammarModifiers(n)
			c.checkGrammarExportDeclaration(n.AsExportDeclaration())
		}
	case ast.KindExportAssignment:
		var illegalContextMessage *diagnostics.Message
		if n.AsExportAssignment().IsExportEquals {
			illegalContextMessage = diagnostics.An_export_assignment_must_be_at_the_top_level_of_a_file_or_module_declaration
		} else {
			illegalContextMessage = diagnostics.A_default_export_must_be_at_the_top_level_of_a_file_or_module_declaration
		}
		if !c.checkGrammarModuleElementContext(n, illegalContextMessage) {
			c.checkGrammarModifiers(n)
		}
	case ast.KindImportClause:
		phase := n.AsImportClause().PhaseModifier
		if !(phase == ast.KindSourceKeyword && c.moduleKind.SupportsSourcePhaseImports()) {
			c.checkGrammarImportClause(n.AsImportClause())
		}
	case ast.KindImportAttributes:
		c.checkGrammarImportAttributeValues(n.AsImportAttributes())
	case ast.KindImportType:
		if attrs := n.AsImportTypeNode().Attributes; attrs != nil {
			c.checkGrammarImportAttributeValues(attrs.AsImportAttributes())
		}
	case ast.KindTypeOperator:
		c.checkGrammarTypeOperatorNode(n.AsTypeOperatorNode())
	case ast.KindNumericLiteral:
		c.checkGrammarNumericLiteral(n.AsNumericLiteral())
	case ast.KindBigIntLiteral:
		c.checkGrammarBigIntLiteral(n.AsBigIntLiteral())
	case ast.KindCallExpression:
		if ast.IsImportCall(n) {
			c.checkGrammarImportCallExpression(n)
		}
		c.checkGrammarTypeArguments(n, n.TypeArgumentList())
	case ast.KindNewExpression:
		c.checkGrammarTypeArguments(n, n.TypeArgumentList())
	case ast.KindTaggedTemplateExpression:
		if !c.checkGrammarTaggedTemplateChain(n.AsTaggedTemplateExpression()) {
			c.checkGrammarTypeArguments(n, n.TypeArgumentList())
		}
	case ast.KindTypeReference:
		c.checkGrammarTypeArguments(n, n.TypeArgumentList())
	case ast.KindExpressionWithTypeArguments:
		c.checkGrammarExpressionWithTypeArguments(n)
	case ast.KindMappedType:
		c.checkGrammarMappedType(n.AsMappedTypeNode())
	case ast.KindDecorator:
		c.checkGrammarDecorator(n.AsDecorator())
	case ast.KindObjectLiteralExpression:
		if grammarObjectLiteralSafe(n) {
			c.checkGrammarObjectLiteralExpression(n.AsObjectLiteralExpression(), false)
		}
	case ast.KindRegularExpressionLiteral:
		c.checkGrammarRegularExpressionLiteral(n.AsRegularExpressionLiteral())
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement:
		c.checkGrammarJsxElement(n)
	case ast.KindJsxExpression:
		c.checkGrammarJsxExpression(n.AsJsxExpression())
	case ast.KindForInStatement, ast.KindForOfStatement:
		c.checkGrammarForInOrForOfStatement(n.AsForInOrOfStatement())
	case ast.KindBreakStatement, ast.KindContinueStatement:
		if !c.checkGrammarStatementInAmbientContext(n) {
			c.checkGrammarBreakOrContinueStatement(n)
		}
	case ast.KindAwaitExpression:
		c.checkGrammarAwaitOrAwaitUsing(n)
	case ast.KindYieldExpression:
		c.checkGrammarYieldExpression(n)
	case ast.KindMetaProperty:
		c.checkGrammarMetaProperty(n.AsMetaProperty())
	case ast.KindPrivateIdentifier:
		if ast.GetContainingClass(n) == nil || (n.Parent != nil && n.Parent.Kind == ast.KindForInStatement) {
			c.checkGrammarPrivateIdentifierExpression(n.AsPrivateIdentifier())
		}
	case ast.KindBlock, ast.KindExpressionStatement, ast.KindIfStatement, ast.KindDoStatement, ast.KindWhileStatement,
		ast.KindForStatement, ast.KindReturnStatement, ast.KindWithStatement, ast.KindSwitchStatement,
		ast.KindLabeledStatement, ast.KindThrowStatement, ast.KindTryStatement, ast.KindEmptyStatement,
		ast.KindDebuggerStatement:
		c.checkGrammarStatementInAmbientContext(n)
	}
	n.ForEachChild(func(child *ast.Node) bool {
		grammarDrive(c, child)
		return false
	})
}

func grammarWriteDiag(b *strings.Builder, d *ast.Diagnostic, prefix string) {
	file := "-"
	if d.File() != nil {
		file = "f"
	}
	fmt.Fprintf(b, "%s|%d|%s|%s|%d|%d|%t|%s", prefix, d.Code(), d.Category().Name(), file, d.Pos(), d.End(), d.SkippedOnNoEmit(), d.MessageKey())
	for _, a := range d.MessageArgs() {
		b.WriteString("|")
		b.WriteString(hex.EncodeToString([]byte(a)))
	}
	b.WriteString("\n")
	for _, r := range d.RelatedInformation() {
		grammarWriteDiag(b, r, prefix+"R")
	}
}

// GrammarFile parses one file, runs the grammar checks on every node, and returns the diagnostics.
func GrammarFile(options *core.CompilerOptions, opts ast.SourceFileParseOptions, text string, kind core.ScriptKind) string {
	file := parser.ParseSourceFile(opts, text, kind)
	c, _ := NewChecker(&grammarProgram{options: options}, nil)
	c.checkGrammarSourceFile(file)
	grammarDrive(c, file.AsNode())
	var b strings.Builder
	for _, d := range c.diagnostics.GetDiagnosticsForFile(file) {
		grammarWriteDiag(&b, d, "E")
	}
	for _, d := range c.suggestionDiagnostics.GetDiagnosticsForFile(file) {
		grammarWriteDiag(&b, d, "S")
	}
	return b.String()
}
