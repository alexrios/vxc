package gocritic

import (
	"go/ast"
	"go/types"
)

func newRangeExprCopy(ctx *context) walker {
	c := &rangeExprCopyChecker{ctx: ctx}
	c.sizeThreshold = int64(ctx.params.Int("sizeThreshold"))
	c.skipTestFuncs = ctx.params.Bool("skipTestFuncs")
	return ctx.statements(c.enterFunc, c.visitStmt, (*ast.RangeStmt)(nil))
}

type rangeExprCopyChecker struct {
	ctx *context

	sizeThreshold int64
	skipTestFuncs bool
}

func (c *rangeExprCopyChecker) enterFunc(fn *ast.FuncDecl) bool {
	return fn.Body != nil &&
		(!c.skipTestFuncs || !c.ctx.isUnitTestFunc(fn))
}

func (c *rangeExprCopyChecker) visitStmt(stmt ast.Stmt) {
	rng, ok := stmt.(*ast.RangeStmt)
	if !ok || rng.Key == nil || rng.Value == nil {
		return
	}
	tv := c.ctx.info.Types[rng.X]
	if !tv.Addressable() {
		return
	}
	if _, ok := tv.Type.(*types.Array); !ok {
		return
	}
	if size, ok := c.ctx.sizeOf(tv.Type); ok && size >= c.sizeThreshold {
		c.warn(rng, size)
	}
}

func (c *rangeExprCopyChecker) warn(rng *ast.RangeStmt, size int64) {
	c.ctx.report(rng, "copy of %s (%d bytes) can be avoided with &%s",
		rng.X, size, rng.X)
}
