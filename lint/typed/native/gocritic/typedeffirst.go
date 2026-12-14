package gocritic

import (
	"go/ast"
	"go/token"
)

func newTypeDefFirst(ctx *context) walker {
	c := &typeDefFirstChecker{ctx: ctx}
	return c
}

type typeDefFirstChecker struct {
	ctx          *context
	trackedTypes map[string]bool
}

func (c *typeDefFirstChecker) walkFile(f *ast.File) {
	if len(f.Decls) == 0 {
		return
	}

	c.trackedTypes = make(map[string]bool)
	for _, decl := range f.Decls {
		c.walkDecl(decl)
	}
}

func (c *typeDefFirstChecker) walkDecl(decl ast.Decl) {
	switch decl := decl.(type) {
	case *ast.FuncDecl:
		if decl.Recv == nil {
			return
		}
		receiver := decl.Recv.List[0]
		typeName := c.receiverType(receiver.Type)
		c.trackedTypes[typeName] = true

	case *ast.GenDecl:
		if decl.Tok != token.TYPE {
			return
		}
		for _, spec := range decl.Specs {
			spec, ok := spec.(*ast.TypeSpec)
			if !ok {
				return
			}
			typeName := spec.Name.Name
			if val, ok := c.trackedTypes[typeName]; ok && val {
				c.warn(decl, typeName)
			}
		}
	}
}

func (c *typeDefFirstChecker) receiverType(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.StarExpr:
		return c.receiverType(e.X)
	case *ast.Ident:
		return e.Name
	case *ast.IndexExpr:
		return c.receiverType(e.X)
	case *ast.IndexListExpr:
		return c.receiverType(e.X)
	default:
		panic("unreachable")
	}
}

func (c *typeDefFirstChecker) warn(cause ast.Node, typeName string) {
	c.ctx.report(cause, "definition of type '%s' should appear before its methods", typeName)
}
