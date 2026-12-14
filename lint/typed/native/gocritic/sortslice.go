package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/typep"
)

func newSortSlice(ctx *context) walker {
	c := &sortSliceChecker{ctx: ctx}
	return ctx.expressions(c.visitExpr, (*ast.CallExpr)(nil))
}

type sortSliceChecker struct {
	ctx *context
}

func (c *sortSliceChecker) visitExpr(expr ast.Expr) {
	call := astcast.ToCallExpr(expr)
	if len(call.Args) != 2 {
		return
	}
	switch qualifiedName(call.Fun) {
	case "sort.Slice", "sort.SliceStable":

	default:
		return
	}

	slice := c.unwrapSlice(call.Args[0])
	lessFunc, ok := call.Args[1].(*ast.FuncLit)
	if !ok {
		return
	}
	if !typep.SideEffectFree(c.ctx.info, slice) {
		return
	}

	ivar, jvar := c.paramIdents(lessFunc.Type)
	if ivar == nil || jvar == nil {
		return
	}

	if len(lessFunc.Body.List) != 1 {
		return
	}
	ret, ok := lessFunc.Body.List[0].(*ast.ReturnStmt)
	if !ok {
		return
	}
	cmp := astcast.ToBinaryExpr(ast.Unparen(ret.Results[0]))
	if !typep.SideEffectFree(c.ctx.info, cmp) {
		return
	}
	switch cmp.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ:

		if !c.containsSlice(cmp.X, slice) && !c.containsSlice(cmp.Y, slice) {
			c.warnSlice(cmp, slice)
		}

		if c.containsIndex(cmp.X, jvar) && c.containsIndex(cmp.Y, ivar) {
			c.warnIndex(cmp, ivar, jvar)
		}
	}
}

func (c *sortSliceChecker) paramIdents(e *ast.FuncType) (ivar, jvar *ast.Ident) {
	idents := make([]*ast.Ident, 0, 2)
	for _, field := range e.Params.List {
		idents = append(idents, field.Names...)
	}
	if len(idents) == 2 {
		return idents[0], idents[1]
	}
	return nil, nil
}

func (c *sortSliceChecker) unwrapSlice(e ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return c.unwrapSlice(e.X)
	case *ast.SliceExpr:
		return e.X
	default:
		return e
	}
}

func (c *sortSliceChecker) containsIndex(e, index ast.Expr) bool {
	return containsNode(e, func(n ast.Node) bool {
		indexing, ok := n.(*ast.IndexExpr)
		if !ok {
			return false
		}
		return astequal.Expr(indexing.Index, index)
	})
}

func (c *sortSliceChecker) containsSlice(e, slice ast.Expr) bool {
	return containsNode(e, func(n ast.Node) bool {
		return astequal.Node(n, slice)
	})
}

func (c *sortSliceChecker) warnSlice(cause ast.Node, slice ast.Expr) {
	c.ctx.report(cause, "cmp func must use %s slice in comparison", slice)
}

func (c *sortSliceChecker) warnIndex(cause ast.Node, ivar, jvar *ast.Ident) {
	c.ctx.report(cause, "unusual order of {%s,%s} params in comparison", ivar, jvar)
}
