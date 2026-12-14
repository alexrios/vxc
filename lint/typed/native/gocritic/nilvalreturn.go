package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/typep"
)

func newNilValReturn(ctx *context) walker {
	c := &nilValReturnChecker{ctx: ctx}
	return ctx.statements(nil, c.visitStmt, (*ast.IfStmt)(nil))
}

type nilValReturnChecker struct {
	ctx *context
}

func (c *nilValReturnChecker) visitStmt(stmt ast.Stmt) {
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok || len(ifStmt.Body.List) != 1 {
		return
	}
	ret, ok := ifStmt.Body.List[0].(*ast.ReturnStmt)
	if !ok {
		return
	}
	expr, ok := ifStmt.Cond.(*ast.BinaryExpr)
	if !ok {
		return
	}
	xIsNil := expr.Op == token.EQL &&
		typep.SideEffectFree(c.ctx.info, expr.X) &&
		qualifiedName(expr.Y) == "nil"
	if !xIsNil {
		return
	}
	for _, res := range ret.Results {
		if astequal.Expr(expr.X, res) {
			c.warn(ret, expr.X)
			break
		}
	}
}

func (c *nilValReturnChecker) warn(cause, val ast.Node) {
	c.ctx.report(cause, "returned expr is always nil; replace %s with nil", val)
}
