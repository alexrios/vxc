package gocritic

import (
	"go/ast"

	"github.com/go-toolsmith/astfmt"
	"golang.org/x/tools/go/ast/inspector"
)

func newUnnecessaryDefer(ctx *context) walker {
	c := &unnecessaryDeferChecker{ctx: ctx}
	return ctx.bodies(func(body inspector.Cursor) {
		first := body.Node().(*ast.BlockStmt)
		for cur := range body.Preorder((*ast.BlockStmt)(nil)) {
			block := cur.Node().(*ast.BlockStmt)
			c.checkDeferBeforeReturn(block, first == block)
			if first == block && len(block.List) > 0 {
				first, _ = block.List[0].(*ast.BlockStmt)
			}
		}
	})
}

type unnecessaryDeferChecker struct{ ctx *context }

func (c *unnecessaryDeferChecker) checkDeferBeforeReturn(funcDecl *ast.BlockStmt, isFunc bool) {
	explicitReturn := false
	retIndex := len(funcDecl.List)
	for i, stmt := range funcDecl.List {
		retStmt, ok := stmt.(*ast.ReturnStmt)
		if !ok {
			continue
		}
		explicitReturn = true
		if !c.isTrivialReturn(retStmt) {
			continue
		}
		retIndex = i
		break
	}
	if retIndex == 0 {
		return
	}

	if deferStmt, ok := funcDecl.List[retIndex-1].(*ast.DeferStmt); ok {
		if isFunc || explicitReturn {
			c.warn(deferStmt)
		}
	}
}

func (c *unnecessaryDeferChecker) isTrivialReturn(ret *ast.ReturnStmt) bool {
	for _, e := range ret.Results {
		if !c.isConstExpr(e) {
			return false
		}
	}
	return true
}

func (c *unnecessaryDeferChecker) isConstExpr(e ast.Expr) bool {
	return c.ctx.info.Types[e].Value != nil
}

func (c *unnecessaryDeferChecker) warn(deferStmt *ast.DeferStmt) {
	s := astfmt.Sprint(deferStmt)
	if fnlit, ok := deferStmt.Call.Fun.(*ast.FuncLit); ok {
		s = "defer " + astfmt.Sprint(fnlit.Type) + "{...}(...)"
	}
	c.ctx.report(deferStmt, "%s is placed just before return", s)
}
