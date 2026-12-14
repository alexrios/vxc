package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/typep"
)

func newWeakCond(ctx *context) walker {
	c := &weakCondChecker{ctx: ctx}
	return ctx.expressions(c.visitExpr, (*ast.BinaryExpr)(nil))
}

type weakCondChecker struct {
	ctx *context
}

func (c *weakCondChecker) visitExpr(expr ast.Expr) {
	cond := astcast.ToBinaryExpr(expr)
	lhs := astcast.ToBinaryExpr(ast.Unparen(cond.X))
	rhs := ast.Unparen(cond.Y)

	x := lhs.X
	if !typep.IsSlice(c.ctx.typeOf(x)) {
		return
	}
	if astcast.ToIdent(lhs.Y).Name != "nil" {
		return
	}

	pat1prefix := cond.Op == token.LAND && lhs.Op == token.NEQ
	pat2prefix := cond.Op == token.LOR && lhs.Op == token.EQL
	if !pat1prefix && !pat2prefix {
		return
	}

	if c.isIndexed(rhs, x) {
		c.warn(expr, "nil check may not be enough, check for len")
	}
}

func (c *weakCondChecker) isIndexed(tree, x ast.Expr) bool {
	return containsNode(tree, func(n ast.Node) bool {
		indexing := astcast.ToIndexExpr(n)
		return astequal.Expr(x, indexing.X)
	})
}

func (c *weakCondChecker) warn(cause ast.Node, suggest string) {
	c.ctx.report(cause, "suspicious `%s`; %s", cause, suggest)
}
