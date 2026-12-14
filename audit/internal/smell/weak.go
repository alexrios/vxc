package smell

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

type effect struct {
	strong bool
	weak   bool
	mock   bool
}

func (e *effect) merge(o effect) {
	e.strong = e.strong || o.strong
	e.weak = e.weak || o.weak
	e.mock = e.mock || o.mock
}

func (e effect) weakOnly() bool {
	return e.weak && !e.strong && !e.mock
}

func (e effect) mockOnly() bool {
	return e.mock && !e.strong && !e.weak
}

var (
	mockMethods = setOf("AssertExpectations", "AssertCalled", "AssertNotCalled", "AssertNumberOfCalls", "EXPECT")
	weakTestify = setOf("NoError", "Nil")
	comparers   = []string{"equal", "compar", "diff", "match", "same", "assert", "expect", "verify", "check", "want", "golden", "cmp", "eq", "valid"}
)

func argAt(x *ast.CallExpr, i int) ast.Expr {
	if i < len(x.Args) {
		return x.Args[i]
	}
	return nil
}

func weakCall(name string, arg ast.Expr, s *scope) effect {
	if arg != nil && successCheck(name, arg, s.fd) {
		return effect{weak: true}
	}
	return effect{strong: true}
}

func successCheck(name string, arg ast.Expr, fd *ast.FuncDecl) bool {
	switch name {
	case "NoError":
		return produced(arg, fd)
	case "Nil":
		return errCheck(arg, fd)
	}
	return false
}

func errCheck(e ast.Expr, fd *ast.FuncDecl) bool {
	return errExpr(e) && produced(e, fd)
}

func weakCond(e ast.Expr, fd *ast.FuncDecl) bool {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}
	return isNilIdent(bin.X) && errCheck(bin.Y, fd) || isNilIdent(bin.Y) && errCheck(bin.X, fd)
}

func isNilIdent(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

func isErrName(name string) bool {
	return name == "err" || strings.HasSuffix(name, "Err") || strings.HasSuffix(name, "err")
}

func errExpr(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return isErrName(x.Name)
	case *ast.SelectorExpr:
		return isErrName(x.Sel.Name)
	}
	return false
}

func intLit(e ast.Expr) string {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return ""
	}
	return lit.Value
}

func produced(e ast.Expr, fd *ast.FuncDecl) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x.Name != "_" && fd != nil && originPlain(x.Name, fd)
	case *ast.CallExpr:
		return plainCall(x, fd)
	case *ast.SelectorExpr:
		return produced(x.X, fd)
	case *ast.IndexExpr:
		return produced(x.X, fd)
	}
	return false
}

func plainCall(call *ast.CallExpr, fd *ast.FuncDecl) bool {
	_, _, name := callee(call)
	if name == "" || name == "recover" || isComparer(name) {
		return false
	}
	return slicesAll(call.Args, func(a ast.Expr) bool { return inputOnly(a, fd) })
}

func slicesAll(xs []ast.Expr, ok func(ast.Expr) bool) bool {
	for _, x := range xs {
		if !ok(x) {
			return false
		}
	}
	return true
}

func isComparer(name string) bool {
	low := strings.ToLower(name)
	for _, c := range comparers {
		if strings.Contains(low, c) {
			return true
		}
	}
	return false
}

func originPlain(name string, fd *ast.FuncDecl) bool {
	defs, ok := 0, true
	ast.Inspect(fd, func(n ast.Node) bool {
		var rhs []ast.Expr
		var idx int
		switch x := n.(type) {
		case *ast.AssignStmt:
			idx = indexOf(x.Lhs, name)
			rhs = x.Rhs
			if idx >= 0 {
				rhs = pick(rhs, idx, len(x.Lhs))
			}
		case *ast.ValueSpec:
			idx = indexOf(identExprs(x.Names), name)
			rhs = pick(x.Values, idx, len(x.Names))
			if idx >= 0 && len(x.Values) == 0 {
				return ok
			}
		case *ast.RangeStmt:
			if isNamed(x.Key, name) || isNamed(x.Value, name) {
				defs++
				ok = false
			}
			return ok
		case *ast.Field:
			for _, id := range x.Names {
				if id.Name == name {
					defs++
					ok = ok && isParam(x, fd)
				}
			}
			return ok
		default:
			return ok
		}
		if idx < 0 {
			return ok
		}
		defs++
		ok = ok && len(rhs) == 1 && plainRHS(rhs[0], fd)
		return ok
	})
	return ok && defs > 0
}

func indexOf(lhs []ast.Expr, name string) int {
	for i, l := range lhs {
		if isNamed(l, name) {
			return i
		}
	}
	return -1
}

func pick(rhs []ast.Expr, i, n int) []ast.Expr {
	switch {
	case i < 0:
		return rhs
	case len(rhs) == n:
		return rhs[i : i+1]
	case len(rhs) == 1:
		return rhs
	}
	return nil
}

func plainRHS(e ast.Expr, fd *ast.FuncDecl) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok && plainCall(call, fd)
}

func inputOnly(e ast.Expr, fd *ast.FuncDecl) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			ok = false
		case *ast.Ident:
			ok = ok && !callDerived(x.Name, fd)
		}
		return ok
	})
	return ok
}

func callDerived(name string, fd *ast.FuncDecl) bool {
	if fd == nil {
		return false
	}
	found := false
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			found = found || (indexOf(x.Lhs, name) >= 0 && hasCall(x.Rhs))
		case *ast.ValueSpec:
			found = found || (indexOf(identExprs(x.Names), name) >= 0 && hasCall(x.Values))
		}
		return !found
	})
	return found
}

func hasCall(xs []ast.Expr) bool {
	found := false
	for _, x := range xs {
		ast.Inspect(x, func(n ast.Node) bool {
			_, isCall := n.(*ast.CallExpr)
			found = found || isCall
			return !found
		})
	}
	return found
}

func isConstructor(name string) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(name), "new")
	return ok && len(name) >= 3 && (rest == "" || startsUpper(name[3:]))
}

func (c *fileCtx) settleArgs(eff effect, x *ast.CallExpr, s *scope) effect {
	if eff.weak && !c.argsPlain(x, s) {
		eff.weak = false
		eff.strong = true
	}
	return eff
}

func (c *fileCtx) argsPlain(x *ast.CallExpr, s *scope) bool {
	for _, a := range x.Args {
		if id, ok := ast.Unparen(a).(*ast.Ident); ok && slices.Contains(s.names, id.Name) {
			continue
		}
		if intLit(a) == "" && !isNilIdent(a) && !produced(a, s.fd) {
			return false
		}
	}
	return true
}

func isParam(f *ast.Field, fd *ast.FuncDecl) bool {
	return slices.Contains(fd.Type.Params.List, f)
}

func readsProduced(fd *ast.FuncDecl) bool {
	names := producedNames(fd)
	if len(names) == 0 {
		return false
	}
	read := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if read {
			return false
		}
		read = slices.ContainsFunc(readPositions(n), func(e ast.Expr) bool {
			return mentions(e, names)
		})
		return !read
	})
	return read
}

func producedNames(fd *ast.FuncDecl) []string {
	var names []string
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			names = append(names, callBound(x.Lhs, x.Rhs)...)
		case *ast.ValueSpec:
			names = append(names, callBound(identExprs(x.Names), x.Values)...)
		}
		return true
	})
	return names
}

func callBound(lhs, rhs []ast.Expr) []string {
	var out []string
	for i, l := range lhs {
		id, ok := l.(*ast.Ident)
		if !ok || id.Name == "_" || isErrName(id.Name) {
			continue
		}
		if r := pick(rhs, i, len(lhs)); len(r) == 1 && isCall(r[0]) {
			out = append(out, id.Name)
		}
	}
	return out
}

func isCall(e ast.Expr) bool {
	_, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok
}

func readPositions(n ast.Node) []ast.Expr {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		return []ast.Expr{x.X, x.Y}
	case *ast.IfStmt:
		return []ast.Expr{x.Cond}
	case *ast.ForStmt:
		return optional(x.Cond)
	case *ast.SwitchStmt:
		return optional(x.Tag)
	case *ast.CallExpr:
		if assertCall(x) {
			return x.Args
		}
	}
	return nil
}

func optional(e ast.Expr) []ast.Expr {
	if e == nil {
		return nil
	}
	return []ast.Expr{e}
}

func assertCall(x *ast.CallExpr) bool {
	_, qualifier, name := callee(x)
	return hasAssertPrefix(name) || hasAssertPrefix(qualifier) || has(equalFuncs, name)
}

func mentions(e ast.Expr, names []string) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && slices.Contains(names, id.Name) {
			found = true
		}
		return !found
	})
	return found
}
