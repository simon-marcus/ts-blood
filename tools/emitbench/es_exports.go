package estransforms

import "github.com/microsoft/TypeScript/tsc/internal/transformers"

// Exported entry points for emitbench: Go's individual transformers are unexported.
func NewUsingDeclarationTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newUsingDeclarationTransformer(opts)
}
func NewEsDecoratorTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newESDecoratorTransformer(opts)
}
func NewClassFieldsTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newClassFieldsTransformer(opts)
}
func NewLogicalAssignmentTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newLogicalAssignmentTransformer(opts)
}
func NewNullishCoalescingTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newNullishCoalescingTransformer(opts)
}
func NewOptionalChainTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newOptionalChainTransformer(opts)
}
func NewOptionalCatchTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newOptionalCatchTransformer(opts)
}
func NewObjectRestSpreadTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newObjectRestSpreadTransformer(opts)
}
func NewForAwaitTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newforawaitTransformer(opts)
}
func NewTaggedTemplateTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newTaggedTemplateLiftRestrictionTransformer(opts)
}
func NewAsyncTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newAsyncTransformer(opts)
}
func NewExponentiationTransformer(opts *transformers.TransformOptions) *transformers.Transformer {
	return newExponentiationTransformer(opts)
}
