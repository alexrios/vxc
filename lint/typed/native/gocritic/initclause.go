package gocritic

import (
	"go/ast"

	"github.com/go-toolsmith/astp"
)

func newInitClause(ctx *context) walker {
	c := &initClauseChecker{ctx: ctx}
	return ctx.statements(nil, c.visitStmt, (*ast.IfStmt)(nil), (*ast.SwitchStmt)(nil))
}

type initClauseChecker struct {
	ctx *context
}

func (c *initClauseChecker) visitStmt(stmt ast.Stmt) {
	initClause := c.getInitClause(stmt)
	if initClause != nil && !astp.IsAssignStmt(initClause) {
		c.warn(stmt, initClause)
	}
}

func (c *initClauseChecker) getInitClause(x ast.Stmt) ast.Stmt {
	switch x := x.(type) {
	case *ast.IfStmt:
		return x.Init
	case *ast.SwitchStmt:
		return x.Init
	default:
		return nil
	}
}

func (c *initClauseChecker) warn(stmt, clause ast.Stmt) {
	name := "if"
	if astp.IsSwitchStmt(stmt) {
		name = "switch"
	}
	c.ctx.report(stmt, "consider to move `%s` before %s", clause, name)
}
