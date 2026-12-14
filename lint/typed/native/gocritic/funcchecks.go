package gocritic

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astcopy"
	"github.com/go-toolsmith/astequal"
	"github.com/go-toolsmith/astp"
	"github.com/go-toolsmith/typep"
	"golang.org/x/tools/go/ast/astutil"
)

type funcDeclVisitor interface {
	visitFuncDecl(*ast.FuncDecl)
}

type funcDeclWalker struct{ v funcDeclVisitor }

func (w funcDeclWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		if decl, ok := decl.(*ast.FuncDecl); ok && decl.Body != nil {
			w.v.visitFuncDecl(decl)
		}
	}
}

type badCond struct{ c *context }

func newBadCond(c *context) walker { return funcDeclWalker{&badCond{c: c}} }

func (v *badCond) visitFuncDecl(decl *ast.FuncDecl) {
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ForStmt:
			v.checkFor(n)
		case ast.Expr:
			v.checkExpr(n)
		}
		return true
	})
}

func (v *badCond) checkExpr(expr ast.Expr) {
	cond := astcast.ToBinaryExpr(expr)
	lhs := astcast.ToBinaryExpr(ast.Unparen(cond.X))
	rhs := astcast.ToBinaryExpr(ast.Unparen(cond.Y))
	if cond.Op != token.LAND {
		return
	}
	if v.lessAndGreater(lhs, rhs) {
		v.c.report(cond, "`%s` condition is %s", cond, "always false")
		return
	}
	if v.equalToBoth(lhs, rhs) {
		v.c.report(cond, "`%s` condition is %s", cond, "suspicious")
	}
}

func (v *badCond) equalToBoth(lhs, rhs *ast.BinaryExpr) bool {
	return lhs.Op == token.EQL && rhs.Op == token.EQL &&
		astequal.Expr(lhs.X, rhs.X) &&
		typep.SideEffectFree(v.c.info, lhs.Y) && typep.SideEffectFree(v.c.info, rhs.Y)
}

func (v *badCond) lessAndGreater(lhs, rhs *ast.BinaryExpr) bool {
	if lhs.Op != token.LSS || rhs.Op != token.GTR || !astequal.Expr(lhs.X, rhs.X) {
		return false
	}
	a := v.c.info.Types[lhs.Y].Value
	b := v.c.info.Types[rhs.Y].Value
	return a != nil && b != nil && constant.Compare(a, token.LSS, b)
}

func (v *badCond) checkFor(stmt *ast.ForStmt) {
	init := astcast.ToAssignStmt(stmt.Init)
	if init.Tok != token.DEFINE || len(init.Lhs) != 1 || len(init.Rhs) != 1 {
		return
	}
	if astcast.ToBasicLit(init.Rhs[0]).Value != "0" {
		return
	}
	iter := astcast.ToIdent(init.Lhs[0])
	cond := astcast.ToBinaryExpr(stmt.Cond)
	var i, n ast.Expr
	var op token.Token
	switch {
	case cond.Op == token.GTR && astequal.Expr(iter, cond.X):
		i, n, op = cond.X, cond.Y, token.LSS
	case cond.Op == token.LSS && astequal.Expr(iter, cond.Y):
		i, n, op = cond.Y, cond.X, token.GTR
	default:
		return
	}
	if !typep.SideEffectFree(v.c.info, n) {
		return
	}
	post := astcast.ToIncDecStmt(stmt.Post)
	if post.Tok != token.INC || !astequal.Expr(iter, i) {
		return
	}
	if couldBeMutated(v.c.info, stmt.Body, n) || couldBeMutated(v.c.info, stmt.Body, iter) {
		return
	}
	suggest := astcopy.BinaryExpr(cond)
	suggest.Op = op
	v.c.report(stmt, "`%s` in loop; probably meant `%s`?", cond, suggest)
}

func isImmutable(info *types.Info, n ast.Expr) bool {
	if astp.IsBasicLit(n) {
		return true
	}
	tv, ok := info.Types[n]
	return ok && !tv.Assignable() && !tv.Addressable()
}

func couldBeMutated(info *types.Info, body ast.Node, dst ast.Expr) bool {
	if isImmutable(info, dst) {
		return false
	}
	if typep.IsPointer(info.TypeOf(dst)) {
		return true
	}
	var isDst func(x ast.Expr) bool
	if dst, ok := dst.(*ast.Ident); ok {
		obj := info.ObjectOf(dst)
		if obj == nil {
			return true
		}
		isDst = func(x ast.Expr) bool {
			id, ok := x.(*ast.Ident)
			return ok && id.Name == dst.Name && info.ObjectOf(id) == obj
		}
	} else {
		isDst = func(x ast.Expr) bool { return astequal.Expr(dst, x) }
	}
	return containsNode(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if n.Op == token.AND && isDst(n.X) {
				return true
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if isDst(lhs) {
					return true
				}
			}
		case *ast.IncDecStmt:
			return isDst(n.X)
		}
		return false
	})
}

type exitAfterDefer struct{ c *context }

func newExitAfterDefer(c *context) walker { return funcDeclWalker{&exitAfterDefer{c: c}} }

func (v *exitAfterDefer) visitFuncDecl(fn *ast.FuncDecl) {
	var deferStmt *ast.DeferStmt
	pre := func(cur *astutil.Cursor) bool {
		if deferStmt != nil && cur.Name() == "Else" {
			return false
		}
		return !astp.IsFuncLit(cur.Node())
	}
	post := func(cur *astutil.Cursor) bool {
		switch n := cur.Node().(type) {
		case *ast.DeferStmt:
			deferStmt = n
		case *ast.CallExpr:
			if _, ok := cur.Parent().(*ast.DeferStmt); ok {
				return true
			}
			if deferStmt != nil {
				switch qualifiedName(n.Fun) {
				case "log.Fatal", "log.Fatalf", "log.Fatalln", "os.Exit":
					v.warn(n, deferStmt)
					return false
				}
			}
		}
		return true
	}
	astutil.Apply(fn.Body, pre, post)
}

func (v *exitAfterDefer) warn(cause *ast.CallExpr, deferStmt *ast.DeferStmt) {
	s := v.c.printer.Sprint(deferStmt)
	if fnlit, ok := deferStmt.Call.Fun.(*ast.FuncLit); ok {
		s = "defer " + v.c.printer.Sprint(fnlit.Type) + "{...}(...)"
	}
	v.c.report(cause, "%s will exit, and `%s` will not run", cause.Fun, s)
}

type captLocal struct {
	funcBodies
	c *context
}

func newCaptLocal(c *context) walker {
	if !c.params.Bool("paramsOnly") {
		return localDefWalker{v: &captLocal{c: c}, info: c.info}
	}
	return captLocalWalker{&captLocal{c: c}}
}

func (v *captLocal) visitLocalDef(id *ast.Ident) {
	if ast.IsExported(id.Name) {
		v.c.report(id, "`%s' should not be capitalized", id)
	}
}

type captLocalWalker struct{ v *captLocal }

func (w captLocalWalker) walkFile(f *ast.File) {
	for _, decl := range f.Decls {
		if decl, ok := decl.(*ast.FuncDecl); ok && decl.Body != nil {
			w.walkSignature(decl)
		}
	}
}

func (w captLocalWalker) walkSignature(decl *ast.FuncDecl) {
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
