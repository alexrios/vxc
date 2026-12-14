package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IdenticalIfElseIfBranchesRule detects duplicate bodies in if chains.
type IdenticalIfElseIfBranchesRule struct{}

// Apply reports the locations of matching branches in an if chain.
func (r *IdenticalIfElseIfBranchesRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "identical-ifelseif-branches".
func (r *IdenticalIfElseIfBranchesRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	getStmtLine := func(s ast.Stmt) int {
		return file.ToPosition(s.Pos()).Line
	}

	w := &rootWalkerIfElseIfIdenticalBranches{getStmtLine: getStmtLine, onFailure: onFailure}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "identical-ifelseif-branches".
func (*IdenticalIfElseIfBranchesRule) Name() string {
	return "identical-ifelseif-branches"
}

type rootWalkerIfElseIfIdenticalBranches struct {
	getStmtLine func(ast.Stmt) int
	onFailure   func(lint.Failure)
}

func (w *rootWalkerIfElseIfIdenticalBranches) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	_, isIfElseIf := n.Else.(*ast.IfStmt)
	if isIfElseIf {
		walker := &lintIfChainIdenticalBranches{
			onFailure:   w.onFailure,
			getStmtLine: w.getStmtLine,
			rootWalker:  w,
		}

		ast.Walk(walker, n)
		return nil
	}

	return w
}

func (w *rootWalkerIfElseIfIdenticalBranches) walkBranch(branch ast.Stmt) {
	if branch == nil {
		return
	}

	walker := &rootWalkerIfElseIfIdenticalBranches{
		onFailure:   w.onFailure,
		getStmtLine: w.getStmtLine,
	}

	ast.Walk(walker, branch)
}

type lintIfChainIdenticalBranches struct {
	getStmtLine         func(ast.Stmt) int
	onFailure           func(lint.Failure)
	branches            []ast.Stmt
	rootWalker          *rootWalkerIfElseIfIdenticalBranches
	hasComplexCondition bool
}

func (w *lintIfChainIdenticalBranches) addBranch(branch ast.Stmt) {
	if branch == nil {
		return
	}

	if w.branches == nil {
		w.resetBranches()
	}

	w.branches = append(w.branches, branch)
}

func (w *lintIfChainIdenticalBranches) resetBranches() {
	w.branches = []ast.Stmt{}
	w.hasComplexCondition = false
}

func (w *lintIfChainIdenticalBranches) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	w.rootWalker.walkBranch(n.Body)

	if n.Init == nil {
		w.addBranch(n.Body)
	}

	if w.isComplexCondition(n.Cond) {
		w.hasComplexCondition = true
	}

	if n.Else != nil {
		if chainedIf, ok := n.Else.(*ast.IfStmt); ok {
			w.Visit(chainedIf)
		} else {
			w.addBranch(n.Else)
			w.rootWalker.walkBranch(n.Else)
		}
	}

	identicalBranches := w.identicalBranches(w.branches)
	for _, branchPair := range identicalBranches {
		msg := fmt.Sprintf(`"if...else if" chain with identical branches (lines %d and %d)`, branchPair[0], branchPair[1])
		confidence := 1.0
		if w.hasComplexCondition {
			confidence = 0.8
		}
		w.onFailure(lint.Failure{
			Confidence: confidence,
			Node:       w.branches[0],
			Category:   lint.FailureCategoryLogic,
			Failure:    msg,
		})
	}

	w.resetBranches()
	return nil
}

func (*lintIfChainIdenticalBranches) isComplexCondition(expr ast.Expr) bool {
	call := astutils.SeekNode[*ast.CallExpr](expr, func(n ast.Node) bool {
		_, ok := n.(*ast.CallExpr)
		return ok
	})

	return call != nil
}

func (w *lintIfChainIdenticalBranches) identicalBranches(branches []ast.Stmt) [][]int {
	result := [][]int{}
	if len(branches) < 2 {
		return result
	}

	hashes := map[string]int{}
	for _, branch := range branches {
		hash := astutils.GoFmt(branch)
		branchLine := w.getStmtLine(branch)
		if match, ok := hashes[hash]; ok {
			result = append(result, []int{match, branchLine})
		}

		hashes[hash] = branchLine
	}

	return result
}
