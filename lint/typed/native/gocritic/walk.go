package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/go-toolsmith/astp"
	"github.com/go-toolsmith/typep"
)

type stmtVisitor interface {
	enterFunc(*ast.FuncDecl) bool
	visitStmt(ast.Stmt) (skipChildren bool)
}

type stmtWalker struct{ v stmtVisitor }

func (w stmtWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		decl, ok := decl.(*ast.FuncDecl)
		if !ok || !w.v.enterFunc(decl) {
			continue
		}
		ast.Inspect(decl.Body, func(x ast.Node) bool {
			if x, ok := x.(ast.Stmt); ok {
				return !w.v.visitStmt(x)
			}
			return true
		})
	}
}

type exprVisitor interface {
	enterFunc(*ast.FuncDecl) bool
	visitExpr(ast.Expr) (skipChildren bool)
}

type exprWalker struct{ v exprVisitor }

func (w exprWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		if decl, ok := decl.(*ast.FuncDecl); ok && !w.v.enterFunc(decl) {
			continue
		}
		ast.Inspect(decl, func(x ast.Node) bool {
			if x, ok := x.(ast.Expr); ok {
				return !w.v.visitExpr(x)
			}
			return true
		})
	}
}

type funcBodies struct{}

func (funcBodies) enterFunc(decl *ast.FuncDecl) bool { return decl.Body != nil }

type allFuncDeclWalker struct{ v funcDeclVisitor }

func (w allFuncDeclWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		if decl, ok := decl.(*ast.FuncDecl); ok {
			w.v.visitFuncDecl(decl)
		}
	}
}

type localDefVisitor interface {
	enterFunc(*ast.FuncDecl) bool
	visitLocalDef(id *ast.Ident)
}

type localDefWalker struct {
	v    localDefVisitor
	info *types.Info
}

func (w localDefWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		decl, ok := decl.(*ast.FuncDecl)
		if !ok || !w.v.enterFunc(decl) {
			continue
		}
		w.walkSignature(decl)
		w.walkBody(decl)
	}
}

func (w localDefWalker) walkSignature(decl *ast.FuncDecl) {
	for _, p := range decl.Type.Params.List {
		for _, id := range p.Names {
			w.v.visitLocalDef(id)
		}
	}
	if decl.Type.Results != nil {
		for _, p := range decl.Type.Results.List {
			for _, id := range p.Names {
				w.v.visitLocalDef(id)
			}
		}
	}
	if decl.Recv != nil && len(decl.Recv.List[0].Names) != 0 {
		w.v.visitLocalDef(decl.Recv.List[0].Names[0])
	}
}

func (w localDefWalker) walkBody(decl *ast.FuncDecl) {
	ast.Inspect(decl.Body, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE {
				return false
			}
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && w.info.Defs[id] != nil {
					w.v.visitLocalDef(id)
				}
			}
			return false
		case *ast.GenDecl:
			for _, spec := range x.Specs {
				spec, ok := spec.(*ast.ValueSpec)
				if !ok {
					return false
				}
				for _, id := range spec.Names {
					w.v.visitLocalDef(id)
				}
			}
			return false
		}
		return true
	})
}

type typeExprVisitor interface {
	enterFunc(*ast.FuncDecl) bool
	visitTypeExpr(ast.Expr) (skipChildren bool)
}

type typeExprWalker struct {
	v    typeExprVisitor
	info *types.Info
}

func (w typeExprWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if !w.v.enterFunc(decl) {
				continue
			}
			w.walkSignature(decl.Type)
			ast.Inspect(decl.Body, w.walk)
		case *ast.GenDecl:
			if decl.Tok != token.IMPORT {
				ast.Inspect(decl, w.walk)
			}
		}
	}
}

func (w typeExprWalker) visit(x ast.Expr) bool { return !w.v.visitTypeExpr(x) }

func (w typeExprWalker) walk(x ast.Node) bool {
	switch x := x.(type) {
	case *ast.ChanType, *ast.MapType, *ast.FuncType, *ast.StructType, *ast.ArrayType:
		return w.visit(x.(ast.Expr))
	case *ast.ParenExpr:
		if typep.IsTypeExpr(w.info, x.X) {
			return w.visit(x)
		}
		return true
	case *ast.StarExpr:
		if typep.IsTypeExpr(w.info, x.X) {
			return w.visit(x)
		}
		return true
	case *ast.CallExpr:
		return w.inspectInner(x.Fun)
	case *ast.SelectorExpr:
		return w.inspectInner(x.X)
	case *ast.InterfaceType:
		if !w.visit(x) {
			return false
		}
		for _, method := range x.Methods.List {
			if ft, ok := method.Type.(*ast.FuncType); ok {
				w.walkSignature(ft)
			} else {
				w.walk(method.Type)
			}
		}
		return false
	}
	return true
}

func (w typeExprWalker) inspectInner(x ast.Expr) bool {
	parens, ok := x.(*ast.ParenExpr)
	if ok && typep.IsTypeExpr(w.info, parens.X) && (astp.IsStarExpr(parens.X) || astp.IsFuncType(parens.X)) {
		ast.Inspect(parens.X, w.walk)
		return false
	}
	return true
}

func (w typeExprWalker) walkSignature(typ *ast.FuncType) {
	for _, p := range typ.Params.List {
		ast.Inspect(p.Type, w.walk)
	}
	if typ.Results != nil {
		for _, p := range typ.Results.List {
			ast.Inspect(p.Type, w.walk)
		}
	}
}

type stmtListVisitor interface {
	enterFunc(*ast.FuncDecl) bool
	visitStmtList(x ast.Node, stmts []ast.Stmt)
}

type stmtListWalker struct{ v stmtListVisitor }

func (w stmtListWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		decl, ok := decl.(*ast.FuncDecl)
		if !ok || !w.v.enterFunc(decl) {
			continue
		}
		ast.Inspect(decl.Body, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.BlockStmt:
				w.v.visitStmtList(x, x.List)
			case *ast.CaseClause:
				w.v.visitStmtList(x, x.Body)
			case *ast.CommClause:
				w.v.visitStmtList(x, x.Body)
			}
			return true
		})
	}
}
