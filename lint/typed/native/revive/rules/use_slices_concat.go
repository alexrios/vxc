package rules

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseSlicesConcatRule suggests combining slices with slices.Concat.
type UseSlicesConcatRule struct{}

// Apply reports nested or consecutive appends that slices.Concat can replace.
func (r *UseSlicesConcatRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks append calls only for Go 1.22 and later.
func (r *UseSlicesConcatRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.Pkg.IsAtLeastGoVersion(lint.Go122) {
		return nil, nil
	}

	var failures []lint.Failure

	walker := lintUseSlicesConcat{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-slices-concat".
func (*UseSlicesConcatRule) Name() string {
	return "use-slices-concat"
}

type lintUseSlicesConcat struct {
	onFailure func(lint.Failure)
}

func (w *lintUseSlicesConcat) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.BlockStmt:
		w.checkConsecutiveAppends(n.List)
	case *ast.CaseClause:
		w.checkConsecutiveAppends(n.Body)
	case *ast.CommClause:
		w.checkConsecutiveAppends(n.Body)
	case *ast.CallExpr:
		appended := appendedSlices(n)
		if len(appended) > 1 && allSideEffectFree(appended[1:]) {
			w.addFailure(n, "replace nested appends by a call to slices.Concat")

			for _, slice := range appended {
				ast.Walk(w, slice)
			}

			return nil
		}
	}

	return w
}

func (w lintUseSlicesConcat) checkConsecutiveAppends(stmts []ast.Stmt) {
	for i := 0; i+1 < len(stmts); i++ {
		name, ok := appendToEmptySliceTarget(stmts[i])
		if !ok {
			continue
		}

		if appendsToTarget(stmts[i+1], name) {
			w.addFailure(stmts[i], "replace consecutive appends by a call to slices.Concat")
		}
	}
}

func (w lintUseSlicesConcat) addFailure(node ast.Node, msg string) {
	w.onFailure(lint.Failure{
		Category:   lint.FailureCategoryMaintenance,
		Node:       node,
		Confidence: 0.8,
		Failure:    msg,
	})
}

func appendToEmptySliceTarget(stmt ast.Stmt) (name string, ok bool) {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return "", false
	}

	target, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || target.Name == "_" {
		return "", false
	}

	if len(appendedSlices(assign.Rhs[0])) != 1 {
		return "", false
	}

	return target.Name, true
}

func appendsToTarget(stmt ast.Stmt, target string) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}

	if !astutils.IsIdent(assign.Lhs[0], target) {
		return false
	}

	call, ok := assign.Rhs[0].(*ast.CallExpr)
	if !ok || !isVariadicAppend(call) || !astutils.IsIdent(call.Args[0], target) {
		return false
	}

	return !usesIdent(call.Args[1], target) && isSideEffectFree(call.Args[1])
}

func allSideEffectFree(exprs []ast.Expr) bool {
	for _, expr := range exprs {
		if !isSideEffectFree(expr) {
			return false
		}
	}

	return true
}

func isSideEffectFree(expr ast.Expr) bool {
	switch expr := expr.(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.ParenExpr:
		return isSideEffectFree(expr.X)
	case *ast.StarExpr:
		return isSideEffectFree(expr.X)
	case *ast.SelectorExpr:
		return isSideEffectFree(expr.X)
	case *ast.IndexExpr:
		return isSideEffectFree(expr.X) && isSideEffectFree(expr.Index)
	case *ast.SliceExpr:
		return isSideEffectFree(expr.X) &&
			(expr.Low == nil || isSideEffectFree(expr.Low)) &&
			(expr.High == nil || isSideEffectFree(expr.High)) &&
			(expr.Max == nil || isSideEffectFree(expr.Max))
	case *ast.CallExpr:

		_, isSliceConversion := expr.Fun.(*ast.ArrayType)

		return isSliceConversion && len(expr.Args) == 1 && isSideEffectFree(expr.Args[0])
	default:
		return false
	}
}

func usesIdent(expr ast.Expr, name string) bool {
	idents := astutils.PickNodes(expr, func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)

		return ok && ident.Name == name
	})

	return len(idents) > 0
}

func appendedSlices(expr ast.Expr) []ast.Expr {
	call, ok := expr.(*ast.CallExpr)
	if !ok || !isVariadicAppend(call) {
		return nil
	}

	if isEmptySliceLiteral(call.Args[0]) {
		return []ast.Expr{call.Args[1]}
	}

	nested := appendedSlices(call.Args[0])
	if nested == nil {
		return nil
	}

	return append(nested, call.Args[1])
}

func isVariadicAppend(call *ast.CallExpr) bool {
	if !astutils.IsIdent(call.Fun, "append") || !call.Ellipsis.IsValid() || len(call.Args) != 2 {
		return false
	}

	return !astutils.IsStringLiteral(call.Args[1])
}

func isEmptySliceLiteral(expr ast.Expr) bool {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok || len(lit.Elts) != 0 {
		return false
	}

	sliceType, ok := lit.Type.(*ast.ArrayType)

	return ok && sliceType.Len == nil
}
