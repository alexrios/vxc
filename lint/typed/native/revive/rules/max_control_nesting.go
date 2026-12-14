package rules

import (
	"errors"
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// MaxControlNestingRule limits the depth of nested control flow.
type MaxControlNestingRule struct {
	max int64
}

const defaultMaxControlNesting = 5

// Apply reports control structures nested beyond the configured depth.
func (r *MaxControlNestingRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "max-control-nesting".
func (r *MaxControlNestingRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	walker := &lintMaxControlNesting{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
		max: int(r.max),
	}

	return walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "max-control-nesting".
func (*MaxControlNestingRule) Name() string {
	return "max-control-nesting"
}

type lintMaxControlNesting struct {
	max             int
	onFailure       func(lint.Failure)
	nestingLevelAcc int
	lastCtrlStmt    ast.Node
}

func (w *lintMaxControlNesting) Visit(n ast.Node) ast.Visitor {
	if w.nestingLevelAcc > w.max {
		w.onFailure(lint.Failure{
			Failure:    fmt.Sprintf("control flow nesting exceeds %d", w.max),
			Confidence: 1,
			Node:       w.lastCtrlStmt,
			Category:   lint.FailureCategoryComplexity,
		})
		return nil
	}

	switch v := n.(type) {
	case *ast.IfStmt:
		w.lastCtrlStmt = v
		w.walkControlledBlock(v.Body)
		if v.Else != nil {
			w.walkControlledBlock(v.Else)
		}
		return nil

	case *ast.ForStmt:
		w.lastCtrlStmt = v
		w.walkControlledBlock(v.Body)
		return nil

	case *ast.CaseClause:
		w.lastCtrlStmt = v
		for _, s := range v.Body {
			w.walkControlledBlock(s)
		}
		return nil

	case *ast.CommClause:
		w.lastCtrlStmt = v
		for _, s := range v.Body {
			w.walkControlledBlock(s)
		}
		return nil

	case *ast.FuncLit:
		walker := &lintMaxControlNesting{
			onFailure: w.onFailure,
			max:       w.max,
		}
		ast.Walk(walker, v.Body)
		return nil
	}

	return w
}

func (w *lintMaxControlNesting) walkControlledBlock(b ast.Node) {
	oldNestingLevel := w.nestingLevelAcc
	w.nestingLevelAcc++
	ast.Walk(w, b)
	w.nestingLevelAcc = oldNestingLevel
}

var _ lint.ConfigurableRule = (*MaxControlNestingRule)(nil)

// Configure sets the maximum nesting depth.
func (r *MaxControlNestingRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.max = defaultMaxControlNesting
		return nil
	}

	maxNesting, ok := arguments[0].(int64)
	if !ok {
		return errors.New(`invalid value passed as argument number to the "max-control-nesting" rule`)
	}
	r.max = maxNesting
	return nil
}
