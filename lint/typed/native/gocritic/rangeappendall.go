package gocritic

import (
	"go/ast"
	"go/token"

	"github.com/go-toolsmith/astcast"
	"golang.org/x/tools/go/ast/inspector"
)

func newRangeAppendAll(ctx *context) walker {
	c := &rangeAppendAllChecker{ctx: ctx}
	return ctx.bodies(func(body inspector.Cursor) {
		for cur := range body.Preorder((*ast.RangeStmt)(nil)) {
			c.visitRange(cur)
		}
	})
}

type rangeAppendAllChecker struct {
	ctx *context
}

func (c *rangeAppendAllChecker) visitRange(cur inspector.Cursor) {
	rangeStmt := cur.Node().(*ast.RangeStmt)
	if len(rangeStmt.Body.List) == 0 {
		return
	}
	rangeIdent, ok := rangeStmt.X.(*ast.Ident)
	if !ok {
		return
	}
	rangeObj := c.ctx.info.ObjectOf(rangeIdent)

	body := cur.Child(rangeStmt.Body)
	for cur := range body.Preorder((*ast.CallExpr)(nil)) {
		appendFrom := c.getValidAppendFrom(cur.Node())
		if appendFrom != nil {
			appendFromObj := c.ctx.info.ObjectOf(appendFrom)
			if appendFromObj == rangeObj {
				c.warn(appendFrom)
			}
		}
	}
}

func (c *rangeAppendAllChecker) getValidAppendFrom(expr ast.Node) *ast.Ident {
	call := astcast.ToCallExpr(expr)
	if len(call.Args) != 2 || call.Ellipsis == token.NoPos {
		return nil
	}
	if qualifiedName(call.Fun) != "append" {
		return nil
	}
	if c.isSliceLiteral(call.Args[0]) {
		return nil
	}
	appendFrom, ok := call.Args[1].(*ast.Ident)
	if !ok {
		return nil
	}
	return appendFrom
}

func (c *rangeAppendAllChecker) isSliceLiteral(arg ast.Expr) bool {
	switch v := arg.(type) {
	case *ast.CompositeLit:
		return true

	case *ast.CallExpr:
		if astcast.ToArrayType(v.Fun) != astcast.NilArrayType && len(v.Args) == 1 {
			id := astcast.ToIdent(v.Args[0])
			return id.Name == "nil" && id.Obj == nil
		}
		return false
	default:
		return false
	}
}

func (c *rangeAppendAllChecker) warn(appendFrom *ast.Ident) {
	c.ctx.report(appendFrom, "append all `%s` data while range it", appendFrom)
}
