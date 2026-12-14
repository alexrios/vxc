package engine

import (
	"fmt"
	"go/ast"
	"go/token"
)

func openGuard(id int, _ string) string {
	return fmt.Sprintf("if vxauditMutant() != %d {", id)
}

func closeGuard(int, string) string {
	return "}"
}

func hasLabel(list []ast.Stmt) bool {
	found := false
	for _, st := range list {
		ast.Inspect(st, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.LabeledStmt:
				found = true
			case *ast.FuncLit:
				return false
			}
			return !found
		})
	}
	return found
}

func (c *collector) emptyList(operator string, anchor ast.Node, open, closing int, list []ast.Stmt) {
	if !c.cfg.Ops[operator] || len(list) == 0 || hasLabel(list) {
		return
	}
	if last, ok := list[len(list)-1].(*ast.BranchStmt); ok && last.Tok == token.FALLTHROUGH {
		return
	}
	first := list[0]
	c.add(operator, anchor, Site{
		Original:    collapse(c.text(c.off(first.Pos()), c.off(list[len(list)-1].End()))),
		Replacement: "emptied",
		pieces:      []Piece{{open, open, openGuard}, {closing, closing, closeGuard}},
		Real:        []TextEdit{{c.off(first.Pos()), c.off(list[len(list)-1].End()), c.noopFor(operator, list)}},
	})
	c.setPosition(first)
}

func (c *collector) setPosition(n ast.Node) {
	last := &c.sites[len(c.sites)-1]
	pos := c.fset.Position(n.Pos())
	last.Line, last.Col = pos.Line, pos.Column
}

func (c *collector) emptyBlock(operator string, b *ast.BlockStmt) {
	c.emptyList(operator, b, c.off(b.Lbrace)+1, c.off(b.Rbrace), b.List)
}

func (c *collector) emptyClause(operator string, cc *ast.CaseClause) {
	if len(cc.Body) == 0 {
		return
	}
	first, last := cc.Body[0], cc.Body[len(cc.Body)-1]
	c.emptyList(operator, cc, c.off(first.Pos()), c.off(last.End()), cc.Body)
}

func (c *collector) ifStmt(n *ast.IfStmt) {
	if n.Init != nil {
		c.inline(n.Init)
	}
	c.condition(n.Cond)
	c.ifNegate(n)
	c.nilCheck(n)
	if c.mustTerminate(n) {
		return
	}
	if !c.claimed[n] {
		c.emptyBlock(BranchIf, n.Body)
	}
	if els, ok := n.Else.(*ast.BlockStmt); ok {
		c.emptyBlock(BranchElse, els)
	}
}

func (c *collector) condition(cond ast.Expr) {
	if id, ok := cond.(*ast.Ident); ok && (id.Name == "true" || id.Name == "false") {
		return
	}
	start, end := c.off(cond.Pos()), c.off(cond.End())
	original := collapse(c.text(start, end))
	if c.cfg.Ops[IfTrue] {
		c.add(IfTrue, cond, Site{
			Original:    original,
			Replacement: "true",
			wrap:        func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() == %d || (%s))", id, inner) },
			Real:        []TextEdit{{start, end, "true"}},
		})
	}
	if c.cfg.Ops[IfFalse] {
		c.add(IfFalse, cond, Site{
			Original:    original,
			Replacement: "false",
			wrap:        func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() != %d && (%s))", id, inner) },
			Real:        []TextEdit{{start, end, "false"}},
		})
	}
}

func (c *collector) forStmt(n *ast.ForStmt) {
	if n.Init != nil {
		c.inline(n.Init)
	}
	if n.Post != nil {
		c.inline(n.Post)
	}
	if n.Cond != nil && c.cfg.Ops[LoopCondition] {
		start, end := c.off(n.Cond.Pos()), c.off(n.Cond.End())
		c.add(LoopCondition, n.Cond, Site{
			Original:    collapse(c.text(start, end)),
			Replacement: "false",
			wrap:        func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() != %d && (%s))", id, inner) },
			Real:        []TextEdit{{start, end, "1 < 1"}},
		})
	}
	c.forTrue(n)
	if !c.endlessTail(n) {
		c.loopBreak(n, n.Body)
		c.loopBreakFirst(n, n.Body)
	}
	if n.Post != nil {
		c.emptyAt(n, func() { c.emptyBlock(LoopBodyRemoval, n.Body) })
	}
}

func (c *collector) rangeStmt(n *ast.RangeStmt) {
	c.loopBreak(n, n.Body)
	c.loopBreakFirst(n, n.Body)
	c.emptyAt(n, func() { c.emptyBlock(LoopBodyRemoval, n.Body) })
}

func (c *collector) emptyAt(anchor ast.Node, add func()) {
	before := len(c.sites)
	add()
	if len(c.sites) > before {
		c.setPosition(anchor)
	}
}

func (c *collector) loopBreakFirst(loop ast.Stmt, body *ast.BlockStmt) {
	if !c.cfg.Ops[LoopBreakFirst] || len(body.List) == 0 || hasLabel(body.List) {
		return
	}
	last := body.List[len(body.List)-1]
	if endsFlow(last) {
		return
	}
	closing := c.off(body.Rbrace)
	c.add(LoopBreakFirst, body, Site{
		Original:    collapse(c.text(c.off(loop.Pos()), c.off(body.Lbrace))),
		Replacement: "break after the first pass",
		pieces: []Piece{{closing, closing, func(id int, _ string) string {
			return fmt.Sprintf(";if vxauditMutant() == %d { break };", id)
		}}},
		Real: []TextEdit{{closing, closing, "break;"}},
	})
	c.setPosition(loop)
}

func endsFlow(s ast.Stmt) bool {
	switch st := s.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	case *ast.ExprStmt:
		call, ok := st.X.(*ast.CallExpr)
		return ok && isPanic(call)
	}
	return false
}

func (c *collector) nilCheck(n *ast.IfStmt) {
	if !c.cfg.Ops[NilCheckRemoval] || n.Init != nil || n.Else != nil || len(n.Body.List) == 0 {
		return
	}
	bin, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ && bin.Op != token.EQL || !isNil(bin.Y) {
		return
	}
	id, ok := bin.X.(*ast.Ident)
	if !ok || id.Name == "err" {
		return
	}
	start, end := c.off(n.Cond.Pos()), c.off(n.Cond.End())
	c.add(NilCheckRemoval, n.Cond, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: "true",
		wrap:        func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() == %d || (%s))", id, inner) },
		Real:        []TextEdit{{start, end, "true"}},
	})
	c.setPosition(n)
}

func (c *collector) loopBreak(loop ast.Stmt, body *ast.BlockStmt) {
	if !c.cfg.Ops[LoopBreak] || len(body.List) == 0 {
		return
	}
	if first, ok := body.List[0].(*ast.BranchStmt); ok && first.Tok == token.BREAK && first.Label == nil {
		return
	}
	open := c.off(body.Lbrace) + 1
	c.add(LoopBreak, body, Site{
		Original:    collapse(c.text(c.off(loop.Pos()), open)),
		Replacement: "break first",
		pieces: []Piece{{open, open, func(id int, _ string) string {
			return fmt.Sprintf(";if vxauditMutant() == %d { break };", id)
		}}},
		Real: []TextEdit{{open, open, " break; "}},
	})
}

func (c *collector) switchStmt(n *ast.SwitchStmt) {
	if n.Init != nil {
		c.inline(n.Init)
	}
	c.defaultRemoval(n, n.Body)
	c.caseSwap(n)
}

func (c *collector) defaultRemoval(sw ast.Stmt, body *ast.BlockStmt) {
	if !c.cfg.Ops[SwitchDefaultRemoval] || c.mustTerminate(sw) {
		return
	}
	for _, st := range body.List {
		if cc, ok := st.(*ast.CaseClause); ok && cc.List == nil {
			c.claimed[cc] = true
			c.emptyAt(cc, func() { c.emptyClause(SwitchDefaultRemoval, cc) })
		}
	}
}

func (c *collector) caseClause(n *ast.CaseClause) {
	sw := c.enclosingSwitch()
	if sw == nil || c.claimed[n] || c.mustTerminate(sw) {
		return
	}
	c.emptyClause(BranchCase, n)
}

func (c *collector) caseSwap(n *ast.SwitchStmt) {
	if !c.cfg.Ops[CaseSwap] {
		return
	}
	typ := ""
	if n.Tag != nil {
		spelled, ok := c.cfg.Typed.Spell(c.cfg.File, c.cfg.Typed.TypeOf(n.Tag))
		if !ok {
			return
		}
		typ = spelled
	}
	for i := 0; i+1 < len(n.Body.List); i++ {
		a, aok := n.Body.List[i].(*ast.CaseClause)
		b, bok := n.Body.List[i+1].(*ast.CaseClause)
		if aok && bok {
			c.swapCases(a, b, typ)
		}
	}
}

func (c *collector) swapCases(a, b *ast.CaseClause, typ string) {
	if len(a.List) != 1 || len(b.List) != 1 || len(a.Body) == 0 || len(b.Body) == 0 || !c.duplicable(a.List[0]) || !c.duplicable(b.List[0]) {
		return
	}
	ea, eb := a.List[0], b.List[0]
	sa, ta := c.off(ea.Pos()), c.off(ea.End())
	sb, tb := c.off(eb.Pos()), c.off(eb.End())
	textA, textB := c.text(sa, ta), c.text(sb, tb)
	if textA == textB || c.sameBody(a, b) {
		return
	}
	c.add(CaseSwap, ea, Site{
		Original:    collapse(textA + " / " + textB),
		Replacement: collapse(textB + " / " + textA),
		pieces:      []Piece{{sa, ta, swapCase(typ, textB)}, {sb, tb, swapCase(typ, textA)}},
		Real:        []TextEdit{{sa, ta, textB}, {sb, tb, textA}},
	})
}

func (c *collector) sameBody(a, b *ast.CaseClause) bool {
	text := func(cc *ast.CaseClause) string {
		return c.text(c.off(cc.Body[0].Pos()), c.off(cc.Body[len(cc.Body)-1].End()))
	}
	return text(a) == text(b)
}

func swapCase(typ, other string) func(int, string) string {
	return func(id int, inner string) string {
		if typ == "" {
			return fmt.Sprintf("(vxauditMutant() == %d && (%s) || vxauditMutant() != %d && (%s))", id, other, id, inner)
		}
		return fmt.Sprintf("func() %s { if vxauditMutant() == %d { return %s }; return %s }()", typ, id, other, inner)
	}
}
