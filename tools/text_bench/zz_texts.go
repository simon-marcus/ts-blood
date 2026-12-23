// Overlay for Go's package checker: the lines of main.blood. Run by compare.py.
package checker

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type textProgram struct {
	Program
	options *core.CompilerOptions
	files   []*ast.SourceFile
}

func (p *textProgram) Options() *core.CompilerOptions  { return p.options }
func (p *textProgram) SourceFiles() []*ast.SourceFile { return p.files }
func (p *textProgram) BindSourceFiles() {
	for _, f := range p.files {
		binder.BindSourceFile(f)
	}
}

func textFile(path string) *ast.SourceFile {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	opts := ast.SourceFileParseOptions{FileName: tspath.RootedFilePath(path), PathKey: tspath.CaseSensitive.PathKey(tspath.RootedPath(path))}
	return parser.ParseSourceFile(opts, string(data), core.ScriptKindTS)
}

// DumpTexts: every line is the index of the file to print and the files of the program.
func DumpTexts(lines []string, symbols bool) {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for i, line := range lines {
		fmt.Fprintf(w, "@ %d\n", i)
		words := strings.Fields(line)
		index, _ := strconv.Atoi(words[0])
		var files []*ast.SourceFile
		broken := false
		for _, path := range words[1:] {
			f := textFile(path)
			broken = broken || len(f.Diagnostics()) != 0
			files = append(files, f)
		}
		if !broken {
			dumpTexts(w, files, index, symbols)
		}
		w.Flush()
	}
}

const (
	textFlagsC = TypeFormatFlagsNoTruncation | TypeFormatFlagsInTypeAlias | TypeFormatFlagsWriteArrayAsGenericType | TypeFormatFlagsUseFullyQualifiedType |
		TypeFormatFlagsMultilineObjectLiterals | TypeFormatFlagsUseAliasDefinedOutsideCurrentScope
	textFlagsD = TypeFormatFlagsGenerateNamesForShadowedTypeParams | TypeFormatFlagsUseStructuralFallback | TypeFormatFlagsWriteTypeArgumentsOfSignature |
		TypeFormatFlagsWriteClassExpressionAsTypeLiteral | TypeFormatFlagsUseTypeOfFunction | TypeFormatFlagsOmitParameterModifiers |
		TypeFormatFlagsUseSingleQuotesForStringLiteralType | TypeFormatFlagsUseInstantiationExpressions | TypeFormatFlagsOmitThisParameter
)

func dumpTexts(w *bufio.Writer, files []*ast.SourceFile, index int, symbols bool) {
	// Go's checker may panic over this small a host: the comparison leaves such files out.
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(w, "panic %v\n", r)
		}
	}()
	put := func(tag string, text string) {
		fmt.Fprintf(w, " %s %s\n", tag, strings.ReplaceAll(text, "\n", "\\n"))
	}
	c, _ := NewChecker(&textProgram{options: &core.CompilerOptions{}, files: files}, nil)
	texts := func(t *Type, n *ast.Node) {
		put("a", c.typeToString(t, nil))
		put("b", c.typeToStringEx(t, n, TypeFormatFlagsNoTruncation, nil))
		put("c", c.typeToStringEx(t, nil, textFlagsC, nil))
		put("d", c.typeToStringEx(t, n, textFlagsD, nil))
	}
	signatures := func(t *Type, n *ast.Node) {
		for _, kind := range []SignatureKind{SignatureKindCall, SignatureKindConstruct} {
			for i, s := range c.getSignaturesOfType(t, kind) {
				if i == 4 {
					break
				}
				put("s", c.signatureToString(s))
				put("w", c.signatureToStringEx(s, n, TypeFormatFlagsWriteArrowStyleSignature|TypeFormatFlagsNoTruncation, nil))
				if predicate := c.getTypePredicateOfSignature(s); predicate != nil {
					put("p", c.typePredicateToString(predicate))
				}
			}
		}
	}
	var visit ast.Visitor
	visit = func(n *ast.Node) bool {
		if ast.IsTypeNode(n) || n.Kind == ast.KindExpressionWithTypeArguments {
			t := c.getTypeFromTypeNode(n)
			fmt.Fprintf(w, "T %d %d %d %d\n", n.Pos(), n.End(), n.Kind, t.id)
			texts(t, n)
			signatures(t, n)
		}
		if s := n.Symbol(); symbols && s != nil {
			fmt.Fprintf(w, "S %d %d %d\n", n.Pos(), n.End(), n.Kind)
			put("n", c.symbolToString(s))
			put("e", c.symbolToStringEx(s, n, ast.SymbolFlagsAll, SymbolFormatFlagsWriteTypeParametersOrArguments|SymbolFormatFlagsUseOnlyExternalAliasing))
			t := c.getTypeOfSymbol(c.getMergedSymbol(s))
			put("t", c.typeToString(t, nil))
			put("u", c.typeToStringEx(t, n, textFlagsD, nil))
			signatures(t, n)
		}
		n.ForEachChild(visit)
		return false
	}
	files[index].ForEachChild(visit)
	fmt.Fprintf(w, "end %d %d %d\n", c.TypeCount, c.SymbolCount, c.SignatureCount)
}
