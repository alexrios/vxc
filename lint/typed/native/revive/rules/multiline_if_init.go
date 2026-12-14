package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// MultilineIfInitRule requires each if initializer to fit on one line.
type MultilineIfInitRule struct{}

// Apply reports if initializers that span multiple lines.
func (r *MultilineIfInitRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "multiline-if-init".
func (r *MultilineIfInitRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	return &lintMultilineIfInit{
		file:      file,
		onFailure: onFailure,
	}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "multiline-if-init".
func (*MultilineIfInitRule) Name() string {
	return "multiline-if-init"
}

type lintMultilineIfInit struct {
	file      *lint.File
	onFailure func(lint.Failure)
}

func (w *lintMultilineIfInit) Visit(n ast.Node) ast.Visitor {
	ifStmt, ok := n.(*ast.IfStmt)
	if !ok || ifStmt.Init == nil {
		return w
	}

	initStart := w.file.ToPosition(ifStmt.Init.Pos())
	initEnd := w.file.ToPosition(ifStmt.Init.End())

	if initEnd.Line-initStart.Line > 0 {
		w.onFailure(lint.Failure{
			Confidence: 1,
			Node:       ifStmt,
			Category:   lint.FailureCategoryStyle,
			Failure:    "if-init statement should not span multiple lines",
		})
	}

	return w
}
