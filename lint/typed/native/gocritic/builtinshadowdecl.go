package gocritic

import (
	"go/ast"
)

func newBuiltinShadowDecl(ctx *context) walker {
	c := &builtinShadowDeclChecker{ctx: ctx}
	return c
}

type builtinShadowDeclChecker struct {
	ctx *context
}

func (c *builtinShadowDeclChecker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:

			if decl.Recv == nil {
				c.checkName(decl.Name)
			}
		case *ast.GenDecl:
			c.visitGenDecl(decl)
		}
	}
}

func (c *builtinShadowDeclChecker) visitGenDecl(decl *ast.GenDecl) {
	for _, spec := range decl.Specs {
		switch spec := spec.(type) {
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				c.checkName(name)
			}
		case *ast.TypeSpec:
			c.checkName(spec.Name)
		}
	}
}

func (c *builtinShadowDeclChecker) checkName(name *ast.Ident) {
	if isBuiltin(name.Name) {
		c.warn(name)
	}
}

func (c *builtinShadowDeclChecker) warn(ident *ast.Ident) {
	c.ctx.report(ident, "shadowing of predeclared identifier: %s", ident)
}
