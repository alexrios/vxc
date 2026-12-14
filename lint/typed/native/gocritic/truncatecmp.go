package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astp"
)

func newTruncateCmp(ctx *context) walker {
	c := &truncateCmpChecker{ctx: ctx}
	c.skipArchDependent = ctx.params.Bool("skipArchDependent")
	return ctx.expressions(c.visitExpr, (*ast.BinaryExpr)(nil))
}

type truncateCmpChecker struct {
	ctx *context

	skipArchDependent bool
}

func (c *truncateCmpChecker) visitExpr(expr ast.Expr) {
	cmp := astcast.ToBinaryExpr(expr)
	switch cmp.Op {
	case token.LSS, token.GTR, token.LEQ, token.GEQ, token.EQL, token.NEQ:
		if astp.IsBasicLit(cmp.X) || astp.IsBasicLit(cmp.Y) {
			return
		}
		leftCast := c.isTruncCast(cmp.X)
		rightCast := c.isTruncCast(cmp.Y)
		switch {
		case leftCast && rightCast:
			return
		case leftCast:
			c.checkCmp(cmp.X, cmp.Y)
		case rightCast:
			c.checkCmp(cmp.Y, cmp.X)
		}
	default:
		return
	}
}

func (c *truncateCmpChecker) isTruncCast(x ast.Expr) bool {
	switch astcast.ToIdent(astcast.ToCallExpr(x).Fun).Name {
	case "int8", "int16", "int32", "uint8", "uint16", "uint32":
		return true
	default:
		return false
	}
}

func (c *truncateCmpChecker) checkCmp(cmpX, cmpY ast.Expr) {
	xcast := astcast.ToCallExpr(cmpX)
	if len(xcast.Args) != 1 {
		return
	}

	x := xcast.Args[0]
	y := cmpY

	xtyp, ok := c.ctx.typeOf(x).Underlying().(*types.Basic)
	if !ok || xtyp.Info()&types.IsInteger == 0 {
		return
	}
	ytyp, ok := c.ctx.typeOf(y).Underlying().(*types.Basic)
	if !ok || xtyp.Info() != ytyp.Info() {
		return
	}

	xsize, ok := c.ctx.sizeOf(xtyp)
	if !ok {
		return
	}
	ysize, ok := c.ctx.sizeOf(ytyp)
	if !ok {
		return
	}
	if xsize <= ysize {
		return
	}

	if c.skipArchDependent {
		switch xtyp.Kind() {
		case types.Int, types.Uint, types.Uintptr:
			return
		}
	}

	c.warn(xcast, xsize*8, ysize*8, xtyp.String())
}

func (c *truncateCmpChecker) warn(cause ast.Expr, xsize, ysize int64, suggest string) {
	c.ctx.report(cause, "truncation in comparison %d->%d bit; cast the other operand to %s instead", xsize, ysize, suggest)
}
