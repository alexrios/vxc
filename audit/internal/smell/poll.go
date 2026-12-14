package smell

import (
	"go/ast"
	"slices"
)

func (c *fileCtx) deadlinePoll(s *scope) bool {
	if len(s.loops) == 0 {
		return false
	}
	loop := s.loops[len(s.loops)-1]
	if loop == nil {
		return false
	}
	return c.hasDeadline(loop) && c.hasCondition(loop, s)
}

func (c *fileCtx) isTimeCall(e ast.Expr, names ...string) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != c.time {
		return false
	}
	return len(names) == 0 || slices.Contains(names, sel.Sel.Name)
}

func (c *fileCtx) timeRooted(e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	if c.isTimeCall(call) {
		return true
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	return ok && c.timeRooted(sel.X)
}

func (c *fileCtx) hasDeadline(loop ast.Node) bool {
	found := false
	ast.Inspect(loop, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		if c.isTimeCall(call, "Until", "Since") {
			found = true
			return false
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "After" && sel.Sel.Name != "Before") {
			return true
		}
		found = c.isTimeCall(sel.X, "Now")
		for _, a := range call.Args {
			found = found || c.isTimeCall(a, "Now")
		}
		return !found
	})
	return found
}

func (c *fileCtx) hasCondition(loop ast.Node, s *scope) bool {
	found := false
	check := func(n ast.Node) {
		if n != nil && !found {
			found = c.hasOtherCall(n, s)
		}
	}
	ast.Inspect(loop, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ForStmt:
			if n == loop {
				if n.Cond != nil {
					check(n.Cond)
				}
			}
		case *ast.IfStmt:
			if n.Init != nil {
				check(n.Init)
			}
			check(n.Cond)
		case *ast.AssignStmt:
			for _, r := range n.Rhs {
				check(r)
			}
		}
		return !found
	})
	return found
}

func (c *fileCtx) hasOtherCall(n ast.Node, s *scope) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		recv, _, name := callee(call)
		switch {
		case c.timeRooted(call):
		case recv != nil && slices.Contains(s.names, recv.Name):
		case recv == nil && slices.Contains(builtinCalls, name):
		default:
			found = true
		}
		return !found
	})
	return found
}

var builtinCalls = []string{"len", "cap", "string", "int", "int64", "append", "min", "max"}
