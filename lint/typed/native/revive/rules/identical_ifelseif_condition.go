package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IdenticalIfElseIfConditionsRule detects repeated conditions in if chains.
type IdenticalIfElseIfConditionsRule struct{}

// Apply reports the locations of matching conditions in an if chain.
func (r *IdenticalIfElseIfConditionsRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "identical-ifelseif-conditions".
func (r *IdenticalIfElseIfConditionsRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	getStmtLine := func(s ast.Stmt) int {
		return file.ToPosition(s.Pos()).Line
	}

	w := &rootWalkerIfElseIfIdenticalConditions{getStmtLine: getStmtLine, onFailure: onFailure}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "identical-ifelseif-conditions".
func (*IdenticalIfElseIfConditionsRule) Name() string {
	return "identical-ifelseif-conditions"
}

type rootWalkerIfElseIfIdenticalConditions struct {
	getStmtLine func(ast.Stmt) int
	onFailure   func(lint.Failure)
}

func (w *rootWalkerIfElseIfIdenticalConditions) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	_, isIfElseIf := n.Else.(*ast.IfStmt)
	if isIfElseIf {
		walker := &lintIfChainIdenticalConditions{
			onFailure:   w.onFailure,
			getStmtLine: w.getStmtLine,
			rootWalker:  w,
		}

		ast.Walk(walker, n)
		return nil
	}

	return w
}

func (w *rootWalkerIfElseIfIdenticalConditions) walkBranch(branch ast.Stmt) {
	if branch == nil {
		return
	}

	walker := &rootWalkerIfElseIfIdenticalConditions{
		onFailure:   w.onFailure,
		getStmtLine: w.getStmtLine,
	}

	ast.Walk(walker, branch)
}

type lintIfChainIdenticalConditions struct {
	getStmtLine func(ast.Stmt) int
	onFailure   func(lint.Failure)
	conditions  map[string]int
	rootWalker  *rootWalkerIfElseIfIdenticalConditions
}

func (w *lintIfChainIdenticalConditions) addCondition(condition ast.Expr, conditionLine int) (line int, match bool) {
	if condition == nil {
		return 0, false
	}

	if w.conditions == nil {
		w.resetConditions()
	}

	hash := astutils.GoFmt(condition)
	identical, ok := w.conditions[hash]
	if ok {
		return identical, true
	}

	w.conditions[hash] = conditionLine
	return 0, false
}

func (w *lintIfChainIdenticalConditions) resetConditions() {
	w.conditions = map[string]int{}
}

func (w *lintIfChainIdenticalConditions) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.IfStmt)
	if !ok {
		return w
	}

	w.rootWalker.walkBranch(n.Body)

	if n.Init == nil {
		currentCondLine := w.rootWalker.getStmtLine(n)
		identicalCondLine, match := w.addCondition(n.Cond, currentCondLine)
		if match {
			w.onFailure(lint.Failure{
				Confidence: 1.0,
				Node:       n,
				Category:   lint.FailureCategoryLogic,
				Failure:    fmt.Sprintf(`"if...else if" chain with identical conditions (lines %d and %d)`, identicalCondLine, currentCondLine),
			})
		}
	}

	if n.Else != nil {
		if chainedIf, ok := n.Else.(*ast.IfStmt); ok {
			w.Visit(chainedIf)
		} else {
			w.rootWalker.walkBranch(n.Else)
		}
	}

	w.resetConditions()
	return nil
}
