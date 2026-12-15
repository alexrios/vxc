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
	if arg != nil && successCheck(name, arg, s.flow) {
		return effect{weak: true}
	}
	return effect{strong: true}
}

func successCheck(name string, arg ast.Expr, fl *flow) bool {
	switch name {
	case "NoError":
		return produced(arg, fl)
	case "Nil":
		return errCheck(arg, fl)
	}
	return false
}

func errCheck(e ast.Expr, fl *flow) bool {
	return errExpr(e) && produced(e, fl)
}

func weakCond(e ast.Expr, fl *flow) bool {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}
	return isNilIdent(bin.X) && errCheck(bin.Y, fl) || isNilIdent(bin.Y) && errCheck(bin.X, fl)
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

func produced(e ast.Expr, fl *flow) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x.Name != "_" && fl != nil && fl.originPlain(x.Name)
	case *ast.CallExpr:
		return plainCall(x, fl)
	case *ast.SelectorExpr:
		return produced(x.X, fl)
	case *ast.IndexExpr:
		return produced(x.X, fl)
	}
	return false
}

func plainCall(call *ast.CallExpr, fl *flow) bool {
	_, _, name := callee(call)
	if name == "" || name == "recover" || isComparer(name) {
		return false
	}
	return slicesAll(call.Args, func(a ast.Expr) bool { return inputOnly(a, fl) })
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

func (fl *flow) originPlain(name string) bool {
	fl.index()
	plain, known := fl.plain[name]
	if !known {
		plain = fl.settlePlain(name)
		fl.plain[name] = plain
	}
	return plain
}

func (fl *flow) settlePlain(name string) bool {
	found := false
	for _, d := range fl.defs {
		if d.name != name || d.unset {
			continue
		}
		if !d.param && (d.rhs == nil || !plainRHS(d.rhs, fl)) {
			return false
		}
		found = true
	}
	return found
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

func plainRHS(e ast.Expr, fl *flow) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok && plainCall(call, fl)
}

func inputOnly(e ast.Expr, fl *flow) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			ok = false
		case *ast.Ident:
			ok = ok && !callDerived(x.Name, fl)
		}
		return ok
	})
	return ok
}

func callDerived(name string, fl *flow) bool {
	if fl == nil {
		return false
	}
	fl.index()
	return slices.ContainsFunc(fl.defs, func(d def) bool { return d.call && d.name == name })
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
		if intLit(a) == "" && !isNilIdent(a) && !produced(a, s.flow) {
			return false
		}
	}
	return true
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
