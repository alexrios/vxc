package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseAnyRule suggests the any alias for empty interfaces.
type UseAnyRule struct{}

// Apply reports empty interfaces that can use any in Go 1.18 or later.
func (r *UseAnyRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks empty interfaces only for Go 1.18 and later.
func (r *UseAnyRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.Pkg.IsAtLeastGoVersion(lint.Go118) {
		return nil, nil
	}

	var failures []lint.Failure

	walker := lintUseAny{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}
	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-any".
func (*UseAnyRule) Name() string {
	return "use-any"
}

type lintUseAny struct {
	onFailure func(lint.Failure)
}

func (w *lintUseAny) Visit(n ast.Node) ast.Visitor {
	it, ok := n.(*ast.InterfaceType)
	if !ok {
		return w
	}

	if len(it.Methods.List) != 0 {
		return w
	}

	w.onFailure(lint.Failure{
		Node:       n,
		Confidence: 1,
		Category:   lint.FailureCategoryNaming,
		Failure:    "since Go 1.18 'interface{}' can be replaced by 'any'",
	})

	return w
}
