package compiler

import (
	"fmt"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func (p *Program) OracleAssignment(normal bool) (int, []int) {
	old := p.opts.SingleThreaded
	defer func() { p.opts.SingleThreaded = old }()
	if normal {
		p.opts.SingleThreaded = core.TSUnknown
	}
	pool := newCheckerPool(p)
	return len(pool.checkers), pool.oracleAssociations()
}

func (r *FileIncludeReason) OracleReason() string {
	prefix := fmt.Sprintf("%d %t %d", r.kind, r.isDefaultLib, r.index)
	if ref := r.referencedFile; ref != nil {
		return fmt.Sprintf("%s %d %d\n%s", prefix, ref.index, ref.synthetic, ref.file)
	}
	if auto := r.automaticTypeDirective; auto != nil {
		return fmt.Sprintf("%s\n%s\n%s", prefix, auto.typeReference, auto.packageId.String())
	}
	if r.canonicalSourceFile != "" {
		return prefix + "\n" + string(r.canonicalSourceFile)
	}
	return prefix
}
