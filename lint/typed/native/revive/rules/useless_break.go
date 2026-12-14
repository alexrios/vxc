package rules

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UselessBreak detects ineffective breaks in switch and select clauses.
type UselessBreak struct{}

// Apply reports redundant breaks and warns when they leave an enclosing loop running.
func (r *UselessBreak) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "useless-break".
func (r *UselessBreak) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintUselessBreak{onFailure, false}
	return w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "useless-break".
func (*UselessBreak) Name() string {
	return "useless-break"
}

type lintUselessBreak struct {
	onFailure  func(lint.Failure)
	inLoopBody bool
}

func (w *lintUselessBreak) Visit(node ast.Node) ast.Visitor {
	switch v := node.(type) {
	case *ast.ForStmt:
		w.inLoopBody = true
		ast.Walk(w, v.Body)
		w.inLoopBody = false
		return nil
	case *ast.RangeStmt:
		w.inLoopBody = true
		ast.Walk(w, v.Body)
		w.inLoopBody = false
		return nil
	case *ast.CommClause:
		w.inspectCaseStatement(v.Body)
		return nil
	case *ast.CaseClause:
		w.inspectCaseStatement(v.Body)
		return nil
	}
	return w
}

func (w *lintUselessBreak) inspectCaseStatement(body []ast.Stmt) {
	l := len(body)
	if l == 0 {
		return
	}

	s := body[l-1]
	if !isUnlabelledBreak(s) {
		return
	}

	msg := "useless break in case clause"
	if w.inLoopBody {
		msg += " (WARN: this break statement affects this switch or select statement and not the loop enclosing it)"
	}

	w.onFailure(lint.Failure{
		Category:   lint.FailureCategoryStyle,
		Confidence: 1,
		Node:       s,
		Failure:    msg,
	})
}

func isUnlabelledBreak(stmt ast.Stmt) bool {
	s, ok := stmt.(*ast.BranchStmt)
	return ok && s.Tok == token.BREAK && s.Label == nil
}
