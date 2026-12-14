package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astp"
)

func newTypeAssertChain(ctx *context) walker {
	c := &typeAssertChainChecker{ctx: ctx}
	return ctx.statements(c.enterFunc, c.visitStmt, (*ast.IfStmt)(nil))
}

type typeAssertChainChecker struct {
	ctx *context

	cause   *ast.IfStmt
	visited map[*ast.IfStmt]bool
	typeSet astSet
}

func (c *typeAssertChainChecker) enterFunc(fn *ast.FuncDecl) bool {
	if fn.Body == nil {
		return false
	}
	c.visited = make(map[*ast.IfStmt]bool)
	return true
}

func (c *typeAssertChainChecker) visitStmt(stmt ast.Stmt) {
	ifstmt, ok := stmt.(*ast.IfStmt)
	if !ok || c.visited[ifstmt] || ifstmt.Init == nil {
		return
	}
	assertion := c.getTypeAssert(ifstmt)
	if assertion == nil {
		return
	}
	c.cause = ifstmt
	c.checkIfStmt(ifstmt, assertion)
}

func (c *typeAssertChainChecker) getTypeAssert(ifstmt *ast.IfStmt) *ast.TypeAssertExpr {
	assign := astcast.ToAssignStmt(ifstmt.Init)
	if len(assign.Lhs) != 2 || len(assign.Rhs) != 1 {
		return nil
	}
	if !astp.IsIdent(assign.Lhs[0]) || assign.Tok != token.DEFINE {
		return nil
	}
	if !astequal.Expr(assign.Lhs[1], ifstmt.Cond) {
		return nil
	}

	assertion, ok := assign.Rhs[0].(*ast.TypeAssertExpr)
	if !ok {
		return nil
	}
	return assertion
}

func (c *typeAssertChainChecker) checkIfStmt(stmt *ast.IfStmt, assertion *ast.TypeAssertExpr) {
	if c.countTypeAssertions(stmt, assertion) >= 2 {
		c.warn()
	}
}

func (c *typeAssertChainChecker) countTypeAssertions(stmt *ast.IfStmt, assertion *ast.TypeAssertExpr) int {
	c.typeSet.clear()

	count := 1
	x := assertion.X
	c.typeSet.insert(assertion.Type)
	for {
		e, ok := stmt.Else.(*ast.IfStmt)
		if !ok {
			return count
		}
		assertion = c.getTypeAssert(e)
		if assertion == nil {
			return count
		}
		if !c.typeSet.insert(assertion.Type) {
			return 0
		}
		if !astequal.Expr(x, assertion.X) {
			return 0
		}
		stmt = e
		count++
		c.visited[e] = true
	}
}

func (c *typeAssertChainChecker) warn() {
	c.ctx.report(c.cause, "rewrite if-else to type switch statement")
}
