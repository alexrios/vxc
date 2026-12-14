package engine

import (
	"fmt"
	"go/ast"
	"go/token"
)

const maxDuplicatedStatement = 2000

var assignInvert = tokenMap(
	token.ADD_ASSIGN, token.SUB_ASSIGN, token.SUB_ASSIGN, token.ADD_ASSIGN,
	token.MUL_ASSIGN, token.QUO_ASSIGN, token.QUO_ASSIGN, token.MUL_ASSIGN,
)

var bwassignInvert = tokenMap(
	token.AND_ASSIGN, token.OR_ASSIGN, token.OR_ASSIGN, token.AND_ASSIGN, token.XOR_ASSIGN, token.AND_ASSIGN,
	token.AND_NOT_ASSIGN, token.AND_ASSIGN, token.SHL_ASSIGN, token.SHR_ASSIGN, token.SHR_ASSIGN, token.SHL_ASSIGN,
)

func tokenMap(pairs ...token.Token) map[token.Token]token.Token {
	out := make(map[token.Token]token.Token, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}

var plainAssign = map[token.Token]bool{
	token.ADD_ASSIGN: true, token.SUB_ASSIGN: true, token.MUL_ASSIGN: true, token.QUO_ASSIGN: true, token.REM_ASSIGN: true,
	token.AND_ASSIGN: true, token.OR_ASSIGN: true, token.XOR_ASSIGN: true, token.AND_NOT_ASSIGN: true,
}

func (c *collector) statements(list []ast.Stmt) {
	for _, st := range list {
		c.listStatement(st)
	}
}

func (c *collector) listStatement(st ast.Stmt) {
	switch s := st.(type) {
	case *ast.IncDecStmt:
		if c.cfg.Ops[IncDec] {
			c.incdec(s)
		}
		c.remove(StatementRemove, s)
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			return
		}
		c.assignment(s, false)
		c.remove(StatementRemove, s)
	case *ast.ExprStmt:
		c.exprStatement(s)
	case *ast.DeferStmt:
		c.remove(DeferRemoval, s)
	case *ast.GoStmt:
		c.goStatement(s)
	case *ast.ReturnStmt:
		if !c.inTail(s) {
			c.remove(EarlyReturnRemoval, s)
		}
	case *ast.BranchStmt:
		c.loopControl(s)
	case *ast.IfStmt:
		c.errorCheck(s)
	}
}

func (c *collector) inline(st ast.Stmt) {
	switch s := st.(type) {
	case *ast.IncDecStmt:
		if c.cfg.Ops[IncDec] {
			c.incdecInline(s)
		}
	case *ast.AssignStmt:
		if s.Tok != token.DEFINE {
			c.assignment(s, true)
		}
	}
}

func guardWrap(id int, inner string) string {
	return fmt.Sprintf("if vxauditMutant() != %d { %s }", id, inner)
}

func (c *collector) remove(operator string, s ast.Stmt) {
	if !c.cfg.Ops[operator] {
		return
	}
	start, end := c.off(s.Pos()), c.off(s.End())
	c.add(operator, s, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: "removed",
		wrap:        guardWrap,
		Real:        []TextEdit{{start, end, c.noopFor(operator, []ast.Stmt{s})}},
	})
}

func (c *collector) exprStatement(s *ast.ExprStmt) {
	call, ok := s.X.(*ast.CallExpr)
	if ok && isPanic(call) {
		if !c.mustTerminate(s) {
			c.remove(PanicRemoval, s)
		}
		return
	}
	if !ok || c.cfg.Ops[StatementRemove] {
		c.remove(StatementRemove, s)
		return
	}
	c.remove(CallRemoval, s)
}

func isPanic(call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	return ok && id.Name == "panic" && id.Obj == nil
}

func (c *collector) rawLimit(n ast.Node) bool {
	return c.off(n.End())-c.off(n.Pos()) <= maxDuplicatedStatement
}

func (c *collector) goStatement(s *ast.GoStmt) {
	if !c.cfg.Ops[GoroutineRemoval] || !c.rawLimit(s) {
		return
	}
	start, end := c.off(s.Pos()), c.off(s.Call.Pos())
	call := c.text(c.off(s.Call.Pos()), c.off(s.End()))
	c.add(GoroutineRemoval, s, Site{
		Original:    collapse(c.text(start, c.off(s.End()))),
		Replacement: collapse(call),
		wrap: func(id int, inner string) string {
			return fmt.Sprintf("if vxauditMutant() == %d { %s } else { %s }", id, call, inner)
		},
		Real: []TextEdit{{start, end, ""}},
	})
}

func (c *collector) loopControl(s *ast.BranchStmt) {
	if !c.cfg.Ops[InvertLoopctrl] || s.Label != nil || (s.Tok != token.BREAK && s.Tok != token.CONTINUE) || !isLoop(c.breakable()) {
		return
	}
	to := token.CONTINUE
	if s.Tok == token.CONTINUE {
		to = token.BREAK
		if c.endlessTail(c.breakable()) {
			return
		}
	}
	start := c.off(s.Pos())
	c.add(InvertLoopctrl, s, Site{
		Original:    s.Tok.String(),
		Replacement: to.String(),
		wrap: func(id int, inner string) string {
			return fmt.Sprintf("if vxauditMutant() == %d { %s } else { %s }", id, to, inner)
		},
		Real: []TextEdit{{start, c.off(s.End()), to.String()}},
	})
}

func (c *collector) errorCheck(s *ast.IfStmt) {
	if !c.cfg.Ops[ErrorCheckRemoval] || s.Else != nil || c.mustTerminate(s) || !c.isErrorCheck(s) {
		return
	}
	c.claimed[s] = true
	c.remove(ErrorCheckRemoval, s)
}

func (c *collector) isErrorCheck(s *ast.IfStmt) bool {
	cond, ok := s.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ || len(s.Body.List) == 0 {
		return false
	}
	if _, isReturn := s.Body.List[len(s.Body.List)-1].(*ast.ReturnStmt); !isReturn {
		return false
	}
	other := cond.X
	if isNil(cond.X) {
		other = cond.Y
	} else if !isNil(cond.Y) {
		return false
	}
	return c.cfg.Typed.IsError(other)
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

func (c *collector) assignment(s *ast.AssignStmt, inline bool) {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return
	}
	if to, ok := assignInvert[s.Tok]; ok && c.cfg.Ops[InvertAssignments] && c.cfg.Typed.IsNumeric(s.Lhs[0]) && (to != token.QUO_ASSIGN || !c.cfg.Typed.IsZero(s.Rhs[0])) {
		c.swapAssign(InvertAssignments, s, to, inline)
	}
	if to, ok := bwassignInvert[s.Tok]; ok && c.cfg.Ops[InvertBwassign] && c.cfg.Typed.IsNumeric(s.Lhs[0]) {
		c.swapAssign(InvertBwassign, s, to, inline)
	}
	if s.Tok == token.ASSIGN && c.cfg.Ops[AssignCompound] && c.cfg.Typed.IsAddable(s.Lhs[0]) {
		c.swapAssign(AssignCompound, s, token.ADD_ASSIGN, inline)
	}
	if plainAssign[s.Tok] && c.cfg.Ops[RemoveSelfAssignments] {
		c.swapAssign(RemoveSelfAssignments, s, token.ASSIGN, inline)
	}
}

func (c *collector) swapAssign(operator string, s *ast.AssignStmt, to token.Token, inline bool) {
	if !c.rawLimit(s) {
		return
	}
	start, end := c.off(s.Pos()), c.off(s.End())
	tok := c.off(s.TokPos)
	tokEnd := tok + len(s.Tok.String())
	mutated := c.text(start, tok) + to.String() + c.text(tokEnd, end)
	c.add(operator, s, Site{
		Original:    collapse(c.text(start, end)),
		Replacement: collapse(mutated),
		wrap:        selectStatement(mutated, inline),
		Real:        []TextEdit{{tok, tokEnd, to.String()}},
	})
}

func selectStatement(mutated string, inline bool) func(int, string) string {
	return func(id int, inner string) string {
		choice := fmt.Sprintf("if vxauditMutant() == %d { %s } else { %s }", id, mutated, inner)
		if inline {
			return "func() { " + choice + " }()"
		}
		return choice
	}
}

func (c *collector) incdecInline(s *ast.IncDecStmt) {
	if c.duplicable(s) {
		c.add(IncDec, s, c.incdecSite(s, true))
	}
}
