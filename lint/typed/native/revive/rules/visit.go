package rules

import "go/ast"

type inspectVisitor struct {
	visit func(ast.Node)
}

func (v *inspectVisitor) Visit(n ast.Node) ast.Visitor {
	v.visit(n)
	return v
}

type functionBodies struct{ visitor ast.Visitor }

func (v *functionBodies) Visit(n ast.Node) ast.Visitor {
	switch n.(type) {
	case *ast.File, *ast.FuncDecl:
		return v
	case *ast.BlockStmt:
		return v.visitor.Visit(n)
	}
	return nil
}
