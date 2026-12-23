// Overlay for Go's package checker: the mode `deep`, see deep.blood.
package checker

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

func deepId(t *Type) TypeId {
	if t == nil {
		return 0
	}
	return t.id
}

// dumpDeep prints what members, instantiation and constraints make of a type. The ids tell the order in which types were made.
func dumpDeep(c *Checker, t *Type) {
	fmt.Printf(" %d %d %d", t.id, t.flags, t.objectFlags)
	for _, prop := range c.getPropertiesOfType(t) {
		fmt.Printf(" p%s:%d:%d", prop.Name(), prop.Flags(), prop.CheckFlags())
		fmt.Printf(":%d", c.getTypeOfSymbol(prop).id)
		fmt.Printf(":%d", c.getWriteTypeOfSymbol(prop).id)
	}
	for _, kind := range []SignatureKind{SignatureKindCall, SignatureKindConstruct} {
		for _, sig := range c.getSignaturesOfType(t, kind) {
			fmt.Printf(" s%d:%d:%d:%d", kind, sig.id, sig.flags, sig.minArgumentCount)
			for _, tp := range sig.TypeParameters() {
				fmt.Printf("<%d", tp.id)
			}
			for _, param := range sig.parameters {
				fmt.Printf(",%s:%d", param.Name(), c.getTypeOfSymbol(param).id)
			}
			fmt.Printf(":%d", c.getReturnTypeOfSignature(sig).id)
		}
	}
	for _, info := range c.getIndexInfosOfType(t) {
		fmt.Printf(" i%d:%d:%t", info.keyType.id, info.valueType.id, info.isReadonly)
	}
	fmt.Printf(" b%d", deepId(c.getBaseConstraintOfType(t)))
	if t.flags&TypeFlagsTypeParameter != 0 {
		fmt.Printf(" d%d", deepId(c.getDefaultFromTypeParameter(t)))
	}
	fmt.Printf(" c%d", deepId(c.getConstraintOfType(t)))
	fmt.Printf(" a%d", c.getApparentType(t).id)
	fmt.Printf(" r%d", c.getReducedApparentType(t).id)
	fmt.Printf(" n%d:%d", c.getNormalizedType(t, false).id, c.getNormalizedType(t, true).id)
	fmt.Printf(" x%d:%d", c.getRestrictiveInstantiation(t).id, c.getPermissiveInstantiation(t).id)
	fmt.Printf(" l%d:%t", c.getRegularTypeOfObjectLiteral(t).id, c.isUniformUnionType(t))
	if t.flags&TypeFlagsObject != 0 && t.objectFlags&ObjectFlagsClassOrInterface != 0 {
		for _, base := range c.getBaseTypes(t) {
			fmt.Printf(" e%d", base.id)
		}
	}
	for _, info := range c.getIndexInfosOfSymbolOfType(t) {
		fmt.Printf(" j%d:%d", info.keyType.id, info.valueType.id)
	}
}

func (c *Checker) getIndexInfosOfSymbolOfType(t *Type) []*IndexInfo {
	if t.symbol == nil || t.symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface|ast.SymbolFlagsTypeLiteral) == 0 {
		return nil
	}
	return c.getIndexInfosOfSymbol(t.symbol)
}
