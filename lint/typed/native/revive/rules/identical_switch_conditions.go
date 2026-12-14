package rules

import (
	"fmt"
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IdenticalSwitchConditionsRule detects repeated switch case conditions.
type IdenticalSwitchConditionsRule struct{}

// Apply reports case conditions that duplicate an earlier condition.
func (r *IdenticalSwitchConditionsRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "identical-switch-conditions".
func (r *IdenticalSwitchConditionsRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintIdenticalSwitchConditions{toPosition: file.ToPosition, onFailure: onFailure}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "identical-switch-conditions".
func (*IdenticalSwitchConditionsRule) Name() string {
	return "identical-switch-conditions"
}

type lintIdenticalSwitchConditions struct {
	toPosition func(token.Pos) token.Position
	onFailure  func(lint.Failure)
}

func (w *lintIdenticalSwitchConditions) Visit(node ast.Node) ast.Visitor {
	switchStmt, ok := node.(*ast.SwitchStmt)
	if !ok {
		return w
	}

	if switchStmt.Tag != nil {
		return w
	}

	hashes := map[string]int{}
	for _, cc := range switchStmt.Body.List {
		caseClause := cc.(*ast.CaseClause)
		caseClauseLine := w.toPosition(caseClause.Pos()).Line
		for _, expr := range caseClause.List {
			hash := astutils.GoFmt(expr)
			if matchLine, ok := hashes[hash]; ok {
				w.onFailure(lint.Failure{
					Confidence: 1.0,
					Node:       caseClause,
					Category:   lint.FailureCategoryLogic,
					Failure:    fmt.Sprintf(`case clause at line %d has the same condition`, matchLine),
				})
			}

			hashes[hash] = caseClauseLine
		}

		ast.Walk(w, caseClause)
	}

	return nil
}
