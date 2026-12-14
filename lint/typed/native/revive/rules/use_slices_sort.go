package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseSlicesSort suggests generic slice functions for sorting.
type UseSlicesSort struct{}

// Apply reports sort package calls that have a slices equivalent.
func (r *UseSlicesSort) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks sort calls only for Go 1.21 and later.
func (r *UseSlicesSort) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.Pkg.IsAtLeastGoVersion(lint.Go121) {
		return nil, nil
	}

	var failures []lint.Failure

	walker := lintSort{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-slices-sort".
func (*UseSlicesSort) Name() string {
	return "use-slices-sort"
}

type lintSort struct {
	onFailure func(lint.Failure)
}

func (w *lintSort) Visit(n ast.Node) ast.Visitor {
	funcCall, ok := n.(*ast.CallExpr)
	if !ok {
		return w
	}

	isCallToSort, sortMethod, sliceMethod := findCallToSortReplacement(funcCall.Fun)
	if !isCallToSort {
		return w
	}

	w.onFailure(lint.Failure{
		Category:   lint.FailureCategoryMaintenance,
		Node:       n,
		Confidence: 1,
		Failure:    fmt.Sprintf("replace sort.%s by slices.%s", sortMethod, sliceMethod),
	})

	return nil
}

func findCallToSortReplacement(expr ast.Expr) (isCallToSort bool, sortMethod, slicesMethod string) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false, "", ""
	}

	if !astutils.IsIdent(sel.X, "sort") {
		return false, "", ""
	}

	sortMethod = sel.Sel.Name
	switch sortMethod {
	case "Float64s", "Ints", "Strings":
		slicesMethod = "Sort"
	case "Slice", "Sort":
		slicesMethod = "SortFunc"
	case "SliceStable", "Stable":
		slicesMethod = "SortStableFunc"
	case "Float64sAreSorted", "IntsAreSorted", "StringsAreSorted":
		slicesMethod = "IsSorted"
	case "IsSorted", "SliceIsSorted":
		slicesMethod = "IsSortedFunc"
	default:
		return false, "", ""
	}

	return true, sortMethod, slicesMethod
}
