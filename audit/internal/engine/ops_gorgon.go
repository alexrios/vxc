package engine

import (
	"fmt"
	"go/ast"
	"go/token"
)

func (c *collector) ifNegate(n *ast.IfStmt) {
	if !c.cfg.Ops[IfNegate] || n.Cond == nil {
		return
	}
	if _, unary := n.Cond.(*ast.UnaryExpr); unary {
		return
	}
	start, end := c.off(n.Cond.Pos()), c.off(n.Cond.End())
	c.add(IfNegate, n.Cond, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: "!(" + collapse(c.text(start, end)) + ")",
		wrap:        func(id int, inner string) string { return fmt.Sprintf("((vxauditMutant() == %d) != (%s))", id, inner) },
		Real:        []TextEdit{{start, end, "!(" + c.text(start, end) + ")"}},
	})
	c.setPosition(n)
}

func (c *collector) forTrue(n *ast.ForStmt) {
	if !c.cfg.Ops[ForTrue] || n.Cond == nil {
		return
	}
	start, end := c.off(n.Cond.Pos()), c.off(n.Cond.End())
	c.add(ForTrue, n.Cond, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: "true",
		wrap:        func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() == %d || (%s))", id, inner) },
		Real:        []TextEdit{{start, end, "true"}},
	})
	c.setPosition(n)
}

func (c *collector) inCaseClause() bool {
	for _, n := range c.stack {
		if _, ok := n.(*ast.CaseClause); ok {
			return true
		}
	}
	return false
}

func (c *collector) resultTypes() ([]string, bool) {
	f := c.fn()
	if f == nil || !f.results {
		return nil, false
	}
	var out []string
	for _, field := range f.typ.Results.List {
		typ, ok := PrintExpr(c.fset, field.Type)
		if !ok {
			return nil, false
		}
		for range max(len(field.Names), 1) {
			out = append(out, typ)
		}
	}
	return out, true
}

func (c *collector) returnResult(r *ast.ReturnStmt, operator string, index int, typ, zero string) {
	e := r.Results[index]
	start, end := c.off(e.Pos()), c.off(e.End())
	c.add(operator, e, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: zero,
		wrap: func(id int, inner string) string {
			return fmt.Sprintf("func() %[1]s { if vxauditMutant() == %[2]d { return %[3]s }; return %[4]s }()", typ, id, zero, inner)
		},
		Real: []TextEdit{{start, end, zero}},
	})
	c.setPosition(r)
}

func (c *collector) errorReturnNil(r *ast.ReturnStmt) {
	if !c.cfg.Ops[ErrorReturnNil] || len(r.Results) < 2 || c.inCaseClause() {
		return
	}
	types, ok := c.resultTypes()
	if !ok || len(types) != len(r.Results) || types[len(types)-1] != "error" {
		return
	}
	last := r.Results[len(r.Results)-1]
	if isNil(last) || !peerErrorExpr(last) {
		return
	}
	c.returnResult(r, ErrorReturnNil, len(r.Results)-1, "error", "nil")
}

func (c *collector) zeroLiteral(r *ast.ReturnStmt) {
	if !c.cfg.Ops[ZeroLiteral] || len(r.Results) == 0 || c.inCaseClause() {
		return
	}
	types, ok := c.resultTypes()
	if !ok || len(types) != len(r.Results) {
		return
	}
	zero, ok := peerZeroLiteral(r.Results[0])
	if !ok {
		return
	}
	c.returnResult(r, ZeroLiteral, 0, types[0], zero)
}

func peerZeroLiteral(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.ParenExpr:
		return peerZeroLiteral(v.X)
	case *ast.BasicLit:
		switch v.Kind {
		case token.INT:
			return "0", true
		case token.FLOAT:
			return "0.0", true
		case token.IMAG:
			return "0i", true
		case token.STRING:
			return `""`, true
		}
	case *ast.Ident:
		if v.Name == "true" || v.Name == "false" {
			return "false", true
		}
	case *ast.CallExpr:
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && sel.Sel.Name == "Errorf" {
				return "nil", true
			}
		}
	}
	return "", false
}

func peerErrorExpr(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.CallExpr:
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				switch pkg.Name + "." + sel.Sel.Name {
				case "fmt.Errorf", "fmt.Errorw", "errors.New", "errors.As", "errors.Is", "errors.Unwrap":
					return true
				}
			}
		}
		if id, ok := v.Fun.(*ast.Ident); ok {
			switch id.Name {
			case "New", "Errorf", "Wrap", "Wrapf":
				return true
			}
		}
	case *ast.CompositeLit:
		if sel, ok := v.Type.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				return pkg.Name == "errors" || hasSuffix(sel.Sel.Name, "Error")
			}
		}
	case *ast.UnaryExpr:
		return v.Op == token.AND
	case *ast.Ident:
		switch v.Name {
		case "nil", "true", "false":
			return false
		}
		return !peerNumericIdent(v.Name)
	case *ast.SelectorExpr:
		return true
	case *ast.IndexExpr:
		return peerErrorExpr(v.X)
	case *ast.IndexListExpr:
		return peerErrorExpr(v.X)
	}
	return false
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func peerNumericIdent(name string) bool {
	return name != "" && name[0] >= '0' && name[0] <= '9'
}

func (c *collector) caseBodySwap(n *ast.CaseClause) {
	if !c.cfg.Ops[CaseBodySwap] || n.List == nil || len(n.Body) == 0 {
		return
	}
	sw := c.enclosingSwitch()
	if sw == nil {
		return
	}
	var clauses []*ast.CaseClause
	var body *ast.BlockStmt
	switch s := sw.(type) {
	case *ast.SwitchStmt:
		body = s.Body
	case *ast.TypeSwitchStmt:
		body = s.Body
	}
	for _, st := range body.List {
		if cc, ok := st.(*ast.CaseClause); ok {
			clauses = append(clauses, cc)
		}
	}
	if len(clauses) < 2 {
		return
	}
	index := -1
	for i, cc := range clauses {
		if cc == n {
			index = i
		}
	}
	if index < 0 {
		return
	}
	other := clauses[index+1:]
	var swap *ast.CaseClause
	if len(other) > 0 {
		swap = other[0]
	} else {
		swap = clauses[index-1]
	}
	if len(swap.Body) == 0 || hasLabel(n.Body) || hasLabel(swap.Body) || endsInFallthrough(n.Body) || endsInFallthrough(swap.Body) {
		return
	}
	open, closing := c.off(n.Body[0].Pos()), c.off(n.Body[len(n.Body)-1].End())
	repl := c.text(c.off(swap.Body[0].Pos()), c.off(swap.Body[len(swap.Body)-1].End()))
	c.add(CaseBodySwap, n, Site{
		Original:    collapse(c.text(open, closing)),
		Replacement: collapse(repl),
		pieces: []Piece{
			{open, open, func(id int, _ string) string {
				return fmt.Sprintf("if vxauditMutant() == %d {\n%s\n} else {", id, repl)
			}},
			{closing, closing, closeGuard},
		},
		Real: []TextEdit{{open, closing, repl}},
	})
	c.setPosition(n)
}

func endsInFallthrough(list []ast.Stmt) bool {
	last, ok := list[len(list)-1].(*ast.BranchStmt)
	return ok && last.Tok == token.FALLTHROUGH
}
