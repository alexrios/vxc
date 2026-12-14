package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
)

func (r *rgRun) isPackage(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	if !ok {
		return false
	}
	_, ok = r.pass.TypesInfo.ObjectOf(id).(*types.PkgName)
	return ok
}

func checkExternalErrorReassign(r *rgRun, n ast.Node) {
	lhs, _, ok := singleAssign2(n)
	sel, selected := lhs.(*ast.SelectorExpr)
	if ok && selected && r.isPackage(sel.X) && types.Identical(r.typeOf(sel.Sel), types.Universe.Lookup("error").Type()) {
		r.report(n, nil, nil, "suspicious reassignment of error from another package", "")
	}
}

func checkReturnAfterHttpError(r *rgRun, n ast.Node) {
	s := n.(*ast.IfStmt)
	if s.Init != nil || s.Else != nil || len(s.Body.List) == 0 {
		return
	}
	c := statementCall(s.Body.List[len(s.Body.List)-1])
	if c != nil && len(c.Args) == 3 && r.isPkgSel(c.Fun, "http", "Error") {
		r.report(s, c.Args[0], nil, "Possibly return is missed after the http.Error call", "")
	}
}

func checkSyncMapLoadAndDelete(r *rgRun, n ast.Node) {
	if !r.goAtLeast(1, 15) {
		return
	}
	for _, list := range stmtLists(n) {
		for i := 1; i < len(list); i++ {
			a, ok := list[i-1].(*ast.AssignStmt)
			if !ok || a.Tok != token.DEFINE || len(a.Lhs) != 2 || len(a.Rhs) != 1 {
				continue
			}
			s, ok := list[i].(*ast.IfStmt)
			if !ok || s.Init != nil || s.Else != nil || len(s.Body.List) == 0 || !eq(s.Cond, a.Lhs[1]) {
				continue
			}
			load, ok := call2(a.Rhs[0], 1)
			if !ok {
				continue
			}
			receiver, ok := selectorOf(load.Fun, "Load")
			if !ok {
				continue
			}
			del := statementCall(s.Body.List[0])
			if del == nil || len(del.Args) != 1 || !eq(load.Args[0], del.Args[0]) {
				continue
			}
			other, ok := selectorOf(del.Fun, "Delete")
			if ok && eq(receiver.X, other.X) && r.pointerTo(receiver.X, "sync", "Map") {
				r.reportList(list[i-1:i+1], []capture{{"m", receiver.X}}, "use $m.LoadAndDelete to perform load+delete operations atomically", "")
			}
		}
	}
}

func checkBadSyncOnceFunc(r *rgRun, n ast.Node) {
	if !r.goAtLeast(1, 21) {
		return
	}
	if c, ok := call2(n, 0); ok {
		if once, ok := r.pkgCall(c.Fun, "sync", "OnceFunc", 1); ok {
			r.report(n, nil, []capture{{"x", once.Args[0]}}, "possible sync.OnceFunc misuse, consider to assign sync.OnceFunc($x) to a variable", "")
		}
		return
	}
	for _, list := range stmtLists(n) {
		for _, s := range list {
			c := statementCall(s)
			if c != nil && len(c.Args) == 1 && r.isPkgSel(c.Fun, "sync", "OnceFunc") {
				r.reportList(list, []capture{{"x", c.Args[0]}}, "possible sync.OnceFunc misuse, sync.OnceFunc($x) result is not used", "")
				break
			}
		}
	}
}
