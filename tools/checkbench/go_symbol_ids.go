// Go overlay for binder. These are observation hooks, installed only in the
// single-threaded library dump. Do not assign or request an ast.SymbolId here.
package binder

import "github.com/microsoft/TypeScript/tsc/internal/ast"

var CheckbenchBound func(*ast.Symbol)
var CheckbenchPrivate func(string, *ast.Symbol)

func GetSymbolNameForPrivateIdentifier(class *ast.Symbol, description string) string {
	name := originalPrivateName(class, description)
	if CheckbenchPrivate != nil {
		CheckbenchPrivate(name, class)
	}
	return name
}
