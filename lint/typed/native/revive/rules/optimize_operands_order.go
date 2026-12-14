package rules

import (
	"fmt"
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// OptimizeOperandsOrderRule suggests ordering boolean operands to avoid unnecessary calls.
type OptimizeOperandsOrderRule struct{}

// Apply suggests moving a call to the right of && or || so short-circuiting can skip it.
func (r *OptimizeOperandsOrderRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "optimize-operands-order".
func (r *OptimizeOperandsOrderRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}
	w := lintOptimizeOperandsOrderExpr{
		onFailure: onFailure,
	}
	return &w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "optimize-operands-order".
func (*OptimizeOperandsOrderRule) Name() string {
	return "optimize-operands-order"
}

type lintOptimizeOperandsOrderExpr struct {
	onFailure func(failure lint.Failure)
}

func (w *lintOptimizeOperandsOrderExpr) Visit(node ast.Node) ast.Visitor {
	binExpr, ok := node.(*ast.BinaryExpr)
	if !ok {
		return w
	}

	switch binExpr.Op {
	case token.LAND, token.LOR:
	default:
		return w
	}

	isCaller := func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}

		ident, isIdent := ce.Fun.(*ast.Ident)
		if !isIdent {
			return true
		}

		return ident.Name != "len" || ident.Obj != nil
	}

	call := astutils.SeekNode[*ast.CallExpr](binExpr.X, isCaller)
	if call == nil {
		return w
	}

	call = astutils.SeekNode[*ast.CallExpr](binExpr.Y, isCaller)
	if call != nil {
		return w
	}

	newExpr := ast.BinaryExpr{X: binExpr.Y, Y: binExpr.X, Op: binExpr.Op}
	w.onFailure(lint.Failure{
		Failure:    fmt.Sprintf("for better performance '%v' might be rewritten as '%v'", astutils.GoFmt(binExpr), astutils.GoFmt(&newExpr)),
		Node:       node,
		Category:   lint.FailureCategoryOptimization,
		Confidence: 0.3,
	})

	return w
}
