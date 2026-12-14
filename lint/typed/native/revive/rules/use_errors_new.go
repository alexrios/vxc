package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseErrorsNewRule suggests errors.New for errors that need no formatting.
type UseErrorsNewRule struct{}

// Apply reports fmt.Errorf calls without formatting in packages targeting Go before 1.26.
func (r *UseErrorsNewRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns no visitor for packages targeting Go 1.26 or later.
func (r *UseErrorsNewRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if file.Pkg.IsAtLeastGoVersion(lint.Go126) {

		return nil, nil
	}

	var failures []lint.Failure

	walker := lintFmtErrorf{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-errors-new".
func (*UseErrorsNewRule) Name() string {
	return "use-errors-new"
}

type lintFmtErrorf struct {
	onFailure func(lint.Failure)
}

func (w *lintFmtErrorf) Visit(n ast.Node) ast.Visitor {
	funcCall, ok := n.(*ast.CallExpr)
	if !ok {
		return w
	}

	isFmtErrorf := astutils.IsPkgDotName(funcCall.Fun, "fmt", "Errorf")
	if !isFmtErrorf {
		return w
	}

	if len(funcCall.Args) > 1 {
		return w
	}

	w.onFailure(lint.Failure{
		Category:   lint.FailureCategoryErrors,
		Node:       n,
		Confidence: 1,
		Failure:    "replace fmt.Errorf by errors.New",
	})

	return w
}
