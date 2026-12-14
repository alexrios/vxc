package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astcopy"
	"github.com/go-toolsmith/typep"
)

func newMethodExprCall(ctx *context) walker {
	c := &methodExprCallChecker{ctx: ctx}
	return ctx.expressions(c.visitExpr, (*ast.CallExpr)(nil))
}

type methodExprCallChecker struct {
	ctx *context
}

func (c *methodExprCallChecker) visitExpr(x ast.Expr) {
	call := astcast.ToCallExpr(x)
	s := astcast.ToSelectorExpr(call.Fun)

	if len(call.Args) < 1 || astcast.ToIdent(call.Args[0]).Name == "nil" {
		return
	}

	if typep.IsTypeExpr(c.ctx.info, s.X) {
		c.warn(call, s)
	}
}

func (c *methodExprCallChecker) warn(cause *ast.CallExpr, s *ast.SelectorExpr) {
	selector := astcopy.SelectorExpr(s)
	selector.X = cause.Args[0]

	if u, ok := selector.X.(*ast.UnaryExpr); ok && u.Op == token.AND {
		selector.X = u.X
	}

	c.ctx.report(cause, "consider to change `%s` to `%s`", cause.Fun, selector)
}
