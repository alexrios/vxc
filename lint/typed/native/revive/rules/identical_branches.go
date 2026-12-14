package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IdenticalBranchesRule detects if statements with matching then and else bodies.
type IdenticalBranchesRule struct{}

// Apply reports identical code on both sides of an if statement.
func (r *IdenticalBranchesRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "identical-branches".
func (r *IdenticalBranchesRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintIdenticalBranches{onFailure: onFailure}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "identical-branches".
func (*IdenticalBranchesRule) Name() string {
	return "identical-branches"
}

type lintIdenticalBranches struct {
	onFailure func(lint.Failure)
}

func (w *lintIdenticalBranches) Visit(node ast.Node) ast.Visitor {
	ifStmt, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	if ifStmt.Else == nil {
		return w
	}

	elseBranch, ok := ifStmt.Else.(*ast.BlockStmt)
	if !ok {
		return w
	}

	if w.identicalBranches(ifStmt.Body, elseBranch) {
		w.onFailure(lint.Failure{
			Confidence: 1.0,
			Node:       ifStmt,
			Category:   lint.FailureCategoryLogic,
			Failure:    "both branches of the if are identical",
		})
	}

	ast.Walk(w, ifStmt.Body)
	ast.Walk(w, ifStmt.Else)
	return nil
}

func (*lintIdenticalBranches) identicalBranches(body, elseBranch *ast.BlockStmt) bool {
	if len(body.List) != len(elseBranch.List) {
		return false
	}

	bodyStr := astutils.GoFmt(body)
	elseStr := astutils.GoFmt(elseBranch)

	return bodyStr == elseStr
}
