package gocritic

import (
	"go/ast"
	"go/types"
)

func newTooManyResultsChecker(ctx *context) walker {
	c := &tooManyResultsChecker{ctx: ctx}
	c.maxParams = ctx.params.Int("maxResults")
	return funcDeclWalker{c}
}

type tooManyResultsChecker struct {
	ctx       *context
	maxParams int
}

func (c *tooManyResultsChecker) visitFuncDecl(decl *ast.FuncDecl) {
	typ := c.ctx.typeOf(decl.Name)
	sig, ok := typ.(*types.Signature)
	if !ok {
		return
	}

	if count := sig.Results().Len(); count > c.maxParams {
		c.warn(decl)
	}
}

func (c *tooManyResultsChecker) warn(n ast.Node) {
	c.ctx.report(n, "function has more than %d results, consider to simplify the function", c.maxParams)
}
