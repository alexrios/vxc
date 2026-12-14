package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// WaitGroupByValueRule detects copies of sync.WaitGroup in function parameters.
type WaitGroupByValueRule struct{}

// Apply reports wait groups passed by value.
func (r *WaitGroupByValueRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "waitgroup-by-value".
func (r *WaitGroupByValueRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := lintWaitGroupByValueRule{onFailure: onFailure}
	return &w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "waitgroup-by-value".
func (*WaitGroupByValueRule) Name() string {
	return "waitgroup-by-value"
}

type lintWaitGroupByValueRule struct {
	onFailure func(lint.Failure)
}

func (w *lintWaitGroupByValueRule) Visit(node ast.Node) ast.Visitor {

	fd, ok := node.(*ast.FuncDecl)
	if !ok {
		return w
	}

	for _, field := range fd.Type.Params.List {
		if !astutils.IsPkgDotName(field.Type, "sync", "WaitGroup") {
			continue
		}

		w.onFailure(lint.Failure{
			Category:   lint.FailureCategoryLogic,
			Confidence: 1,
			Node:       field,
			Failure:    "sync.WaitGroup passed by value, the function will get a copy of the original one",
		})
	}

	return nil
}
