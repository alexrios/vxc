package gocritic

import (
	"go/ast"

	"golang.org/x/tools/go/ast/inspector"
)

type fileWalker func(*ast.File)

func (w fileWalker) walkFile(f *ast.File) { w(f) }

func (c *context) bodies(visit func(inspector.Cursor)) walker {
	return fileWalker(func(*ast.File) {
		for decl := range c.file.Preorder((*ast.FuncDecl)(nil)) {
			if body := decl.Node().(*ast.FuncDecl).Body; body != nil {
				visit(decl.Child(body))
			}
		}
	})
}

func (c *context) statements(enter func(*ast.FuncDecl) bool, visit func(ast.Stmt), kinds ...ast.Node) walker {
	return c.bodies(func(body inspector.Cursor) {
		if enter != nil && !enter(body.Parent().Node().(*ast.FuncDecl)) {
			return
		}
		for cur := range body.Preorder(kinds...) {
			visit(cur.Node().(ast.Stmt))
		}
	})
}

func (c *context) expressions(visit func(ast.Expr), kinds ...ast.Node) walker {
	kinds = append(kinds, (*ast.FuncDecl)(nil))
	return fileWalker(func(*ast.File) {
		c.file.Inspect(kinds, func(cur inspector.Cursor) bool {
			if fn, ok := cur.Node().(*ast.FuncDecl); ok {
				return fn.Body != nil
			}
			visit(cur.Node().(ast.Expr))
			return true
		})
	})
}
