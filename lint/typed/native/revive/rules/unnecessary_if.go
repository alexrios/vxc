package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UnnecessaryIfRule simplifies conditionals that produce boolean values.
type UnnecessaryIfRule struct{}

// Apply reports returns and assignments that can use the condition directly.
func (r *UnnecessaryIfRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "unnecessary-if".
func (r *UnnecessaryIfRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintUnnecessaryIf{onFailure: onFailure}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "unnecessary-if".
func (*UnnecessaryIfRule) Name() string {
	return "unnecessary-if"
}

type lintUnnecessaryIf struct {
	onFailure func(lint.Failure)
}

func (w *lintUnnecessaryIf) Visit(node ast.Node) ast.Visitor {
	ifStmt, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	mustSkip := ifStmt.Else == nil || ifStmt.Init != nil
	if mustSkip {
		return w
	}

	elseBranch, ok := ifStmt.Else.(*ast.BlockStmt)
	if !ok {
		return w
	}

	thenStmts := ifStmt.Body.List
	elseStmts := elseBranch.List
	if len(thenStmts) != 1 || len(elseStmts) != 1 {
		return w
	}

	var replacement string
	var thenBool bool
	switch thenStmt := thenStmts[0].(type) {
	case *ast.ReturnStmt:
		replacement, thenBool = w.replacementForReturnStmt(thenStmt, elseStmts)
	case *ast.AssignStmt:
		replacement, thenBool = w.replacementForAssignmentStmt(thenStmt, elseStmts)
	default:
		return w
	}

	if replacement == "" {
		return w
	}

	cond := w.condAsString(ifStmt.Cond, !thenBool)
	msg := "replace this conditional by: " + replacement + " " + cond

	w.onFailure(lint.Failure{
		Confidence: 1.0,
		Node:       ifStmt,
		Category:   lint.FailureCategoryLogic,
		Failure:    msg,
	})

	return nil
}

var relationalOppositeOf = sync.OnceValue(func() map[token.Token]token.Token {
	return map[token.Token]token.Token{
		token.EQL: token.NEQ,
		token.GEQ: token.LSS,
		token.GTR: token.LEQ,
		token.LEQ: token.GTR,
		token.LSS: token.GEQ,
		token.NEQ: token.EQL,
	}
})

func (*lintUnnecessaryIf) condAsString(cond ast.Expr, mustNegate bool) string {
	result := astutils.GoFmt(cond)

	if mustNegate {
		result = "!(" + result + ")"

		if binExp, ok := cond.(*ast.BinaryExpr); ok {
			originalOp := binExp.Op
			opposite, ok := relationalOppositeOf()[originalOp]
			if ok {
				binExp.Op = opposite
				result = astutils.GoFmt(binExp)
				binExp.Op = originalOp
			}
		}
	}

	return result
}

func (w *lintUnnecessaryIf) replacementForAssignmentStmt(thenStmt *ast.AssignStmt, elseStmts []ast.Stmt) (replacement string, thenBool bool) {
	thenValue, ok := w.isSingleBooleanLiteral(thenStmt.Rhs)
	if !ok {
		return "", false
	}

	elseStmt, ok := elseStmts[0].(*ast.AssignStmt)
	if !ok {
		return "", false
	}

	if thenStmt.Tok != elseStmt.Tok || len(thenStmt.Lhs) != 1 || len(elseStmt.Lhs) != 1 {
		return "", false
	}

	thenLHS := astutils.GoFmt(thenStmt.Lhs[0])
	if thenLHS != astutils.GoFmt(elseStmt.Lhs[0]) {
		return "", false
	}

	elseValue, ok := w.isSingleBooleanLiteral(elseStmt.Rhs)
	if !ok || thenValue == elseValue {
		return "", false
	}

	return fmt.Sprintf("%s %s", thenLHS, thenStmt.Tok.String()), thenValue
}

func (w *lintUnnecessaryIf) replacementForReturnStmt(thenStmt *ast.ReturnStmt, elseStmts []ast.Stmt) (replacement string, thenBool bool) {
	thenValue, ok := w.isSingleBooleanLiteral(thenStmt.Results)
	if !ok {
		return "", false
	}

	elseStmt, ok := elseStmts[0].(*ast.ReturnStmt)
	if !ok {
		return "", false
	}

	elseValue, ok := w.isSingleBooleanLiteral(elseStmt.Results)
	if !ok || thenValue == elseValue {
		return "", false
	}

	return "return", thenValue
}

func (*lintUnnecessaryIf) isSingleBooleanLiteral(exprs []ast.Expr) (value, ok bool) {
	if len(exprs) != 1 {
		return false, false
	}

	ident, ok := exprs[0].(*ast.Ident)
	if !ok {
		return false, false
	}

	return ident.Name == "true", ident.Name == "true" || ident.Name == "false"
}
