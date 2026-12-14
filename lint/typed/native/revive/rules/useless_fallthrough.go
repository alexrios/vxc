package rules

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UselessFallthroughRule warns on useless fallthroughs in switch case clauses.
type UselessFallthroughRule struct{}

// Apply applies the rule to given file.
func (r *UselessFallthroughRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor uses attached comments to lower confidence in fallthrough warnings.
func (r *UselessFallthroughRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	commentsMap := file.CommentMap()

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintUselessFallthrough{onFailure: onFailure, commentsMap: commentsMap}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*UselessFallthroughRule) Name() string {
	return "useless-fallthrough"
}

type lintUselessFallthrough struct {
	onFailure   func(lint.Failure)
	commentsMap ast.CommentMap
}

func (w *lintUselessFallthrough) Visit(node ast.Node) ast.Visitor {
	switchStmt, ok := node.(*ast.SwitchStmt)
	if !ok {
		return w
	}

	if switchStmt.Tag == nil {
		return w
	}

	casesCount := len(switchStmt.Body.List)
	for i := range casesCount - 1 {
		caseClause := switchStmt.Body.List[i].(*ast.CaseClause)
		caseBody := caseClause.Body

		if len(caseBody) != 1 {
			continue
		}

		branchStmt, ok := caseBody[0].(*ast.BranchStmt)
		if !ok || branchStmt.Tok != token.FALLTHROUGH {
			continue
		}

		confidence := 1.0
		if nextCaseClause := switchStmt.Body.List[i+1].(*ast.CaseClause); nextCaseClause.List == nil {
			continue
		}
		if _, ok := w.commentsMap[branchStmt]; ok {
			confidence = 0.5
		}

		w.onFailure(lint.Failure{
			Confidence: confidence,
			Node:       branchStmt,
			Category:   lint.FailureCategoryStyle,
			Failure:    `this "fallthrough" can be removed by consolidating this case clause with the next one`,
		})

		ast.Walk(w, caseClause)
	}

	return nil
}
