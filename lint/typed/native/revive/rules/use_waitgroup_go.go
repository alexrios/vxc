package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UseWaitGroupGoRule suggests starting tracked goroutines with WaitGroup.Go.
type UseWaitGroupGoRule struct{}

// Apply reports Add and Done patterns that WaitGroup.Go can replace.
func (r *UseWaitGroupGoRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks goroutine launches only for Go 1.25 and later.
func (r *UseWaitGroupGoRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.Pkg.IsAtLeastGoVersion(lint.Go125) {
		return nil, nil
	}

	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintUseWaitGroupGo{
		onFailure: onFailure,
	}

	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "use-waitgroup-go".
func (*UseWaitGroupGoRule) Name() string {
	return "use-waitgroup-go"
}

type lintUseWaitGroupGo struct {
	onFailure func(lint.Failure)
}

func (w *lintUseWaitGroupGo) Visit(node ast.Node) ast.Visitor {

	block, ok := node.(*ast.BlockStmt)
	if !ok {
		return w
	}

	w.analyzeBlock(block)

	return w
}

func (w *lintUseWaitGroupGo) analyzeBlock(b *ast.BlockStmt) {

	stmts := b.List
	for i := 0; i < len(stmts); i++ {
		stmt := stmts[i]
		if !w.isCallToWgAdd(stmt) {
			continue
		}

		call := stmt

		for i++; i < len(stmts); i++ {
			stmt := stmts[i]

			goStmt := w.findGoStmtWithWgDone(stmt)
			if goStmt == nil {
				continue
			}

			w.onFailure(lint.Failure{
				Confidence: 1,
				Node:       call,
				Category:   lint.FailureCategoryStyle,
				Failure:    "replace wg.Add()...go {...wg.Done()...} with wg.Go(...)",
			})

			break
		}
	}
}

func (w *lintUseWaitGroupGo) findGoStmtWithWgDone(stmt ast.Stmt) *ast.GoStmt {
	switch s := stmt.(type) {
	case *ast.GoStmt:
		if w.hasCallToWgDone(s) {
			return s
		}
	case *ast.ForStmt:
		return w.seekGoStmtWithWgDoneInBlock(s.Body)
	case *ast.RangeStmt:
		return w.seekGoStmtWithWgDoneInBlock(s.Body)
	}
	return nil
}

func (w *lintUseWaitGroupGo) seekGoStmtWithWgDoneInBlock(block *ast.BlockStmt) *ast.GoStmt {
	if block == nil {
		return nil
	}
	for _, s := range block.List {
		goStmt, ok := s.(*ast.GoStmt)
		if ok && w.hasCallToWgDone(goStmt) {
			return goStmt
		}
	}
	return nil
}

func (*lintUseWaitGroupGo) hasCallToWgDone(goStmt *ast.GoStmt) bool {
	funcLit, ok := goStmt.Call.Fun.(*ast.FuncLit)
	if !ok {
		return false
	}

	wgDoneStmt := astutils.SeekNode[ast.Node](funcLit.Body, wgDonePicker)

	return wgDoneStmt != nil
}

func (*lintUseWaitGroupGo) isCallToWgAdd(stmt ast.Stmt) bool {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}

	call, ok := expr.X.(*ast.CallExpr)

	return ok && astutils.IsPkgDotName(call.Fun, "wg", "Add")
}

func wgDonePicker(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	result := ok && astutils.IsPkgDotName(call.Fun, "wg", "Done")
	return result
}
