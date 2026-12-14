package engine

import "go/ast"

type funcContext struct {
	results bool
	typ     *ast.FuncType
	tail    map[ast.Stmt]bool
}

func newFuncContext(typ *ast.FuncType, body *ast.BlockStmt) *funcContext {
	f := &funcContext{typ: typ, results: typ != nil && typ.Results != nil && len(typ.Results.List) > 0, tail: map[ast.Stmt]bool{}}
	f.markList(body.List)
	return f
}

func (f *funcContext) markList(list []ast.Stmt) {
	if len(list) > 0 {
		f.mark(list[len(list)-1])
	}
}

func (f *funcContext) mark(s ast.Stmt) {
	f.tail[s] = true
	switch v := s.(type) {
	case *ast.BlockStmt:
		f.markList(v.List)
	case *ast.IfStmt:
		f.markList(v.Body.List)
		if v.Else != nil {
			f.mark(v.Else)
		}
	case *ast.SwitchStmt:
		f.markClauses(v.Body)
	case *ast.TypeSwitchStmt:
		f.markClauses(v.Body)
	case *ast.SelectStmt:
		f.markClauses(v.Body)
	case *ast.LabeledStmt:
		f.mark(v.Stmt)
	}
}

func (f *funcContext) markClauses(body *ast.BlockStmt) {
	for _, st := range body.List {
		switch cc := st.(type) {
		case *ast.CaseClause:
			f.markList(cc.Body)
		case *ast.CommClause:
			f.markList(cc.Body)
		}
	}
}

func (c *collector) fn() *funcContext {
	if len(c.funcs) == 0 {
		return nil
	}
	return c.funcs[len(c.funcs)-1]
}

func (c *collector) parent() ast.Node {
	if len(c.stack) == 0 {
		return nil
	}
	return c.stack[len(c.stack)-1]
}

func (c *collector) inTail(s ast.Stmt) bool {
	f := c.fn()
	return f == nil || f.tail[s]
}

func (c *collector) mustTerminate(s ast.Stmt) bool {
	f := c.fn()
	return f == nil || (f.results && f.tail[s])
}

func (c *collector) breakable() ast.Node {
	for i := len(c.stack) - 1; i >= 0; i-- {
		switch c.stack[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			return c.stack[i]
		case *ast.FuncLit:
			return nil
		}
	}
	return nil
}

func isLoop(n ast.Node) bool {
	switch n.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		return true
	}
	return false
}

func (c *collector) enclosingSwitch() ast.Stmt {
	for i := len(c.stack) - 1; i >= 0; i-- {
		switch v := c.stack[i].(type) {
		case *ast.SwitchStmt:
			return v
		case *ast.TypeSwitchStmt:
			return v
		case *ast.FuncLit:
			return nil
		}
	}
	return nil
}

func (c *collector) endlessTail(loop ast.Node) bool {
	f, ok := loop.(*ast.ForStmt)
	return ok && f.Cond == nil && c.mustTerminate(f)
}
