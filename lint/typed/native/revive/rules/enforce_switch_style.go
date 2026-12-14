package rules

import (
	"fmt"
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// EnforceSwitchStyleRule checks the presence and position of default clauses.
type EnforceSwitchStyleRule struct {
	allowNoDefault      bool
	allowDefaultNotLast bool
}

var _ lint.ConfigurableRule = (*EnforceSwitchStyleRule)(nil)

// Configure sets whether switches may omit default or place it before other cases.
func (r *EnforceSwitchStyleRule) Configure(arguments lint.Arguments) error {
	r.allowNoDefault = false
	r.allowDefaultNotLast = false

	if len(arguments) < 1 {
		return nil
	}

	for _, arg := range arguments {
		argStr, ok := arg.(string)
		if !ok {
			return fmt.Errorf("invalid argument for rule %s; expected string but got %T", r.Name(), arg)
		}
		switch {
		case isRuleOption(argStr, "allowNoDefault"):
			r.allowNoDefault = true
		case isRuleOption(argStr, "allowDefaultNotLast"):
			r.allowDefaultNotLast = true
		default:
			return fmt.Errorf(`invalid argument %q for rule %s; expected "allowNoDefault" or "allowDefaultNotLast"`, argStr, r.Name())
		}
	}

	return nil
}

// Apply reports missing or misplaced default clauses in switches.
func (r *EnforceSwitchStyleRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "enforce-switch-style".
func (r *EnforceSwitchStyleRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure
	return &inspectVisitor{visit: func(n ast.Node) {
		var body *ast.BlockStmt
		var node ast.Node
		switch s := n.(type) {
		case *ast.SwitchStmt:
			body = s.Body
			node = s
		case *ast.TypeSwitchStmt:
			body = s.Body
			node = s
		default:
			return
		}

		defaultClause, isLast := r.seekDefaultCase(body)
		hasDefault := defaultClause != nil

		if !hasDefault && r.allowNoDefault {
			return
		}

		if !hasDefault && !r.allowNoDefault {

			if !r.allBranchesEndWithJumpStmt(body) {
				failures = append(failures, lint.Failure{
					Confidence: 1,
					Node:       node,
					Category:   lint.FailureCategoryStyle,
					Failure:    "switch must have a default case clause",
				})
			}

			return
		}

		if r.allowDefaultNotLast || isLast {
			return
		}

		failures = append(failures, lint.Failure{
			Confidence: 1,
			Node:       defaultClause,
			Category:   lint.FailureCategoryStyle,
			Failure:    "default case clause must be the last one",
		})

	}}, func() []lint.Failure { return failures }
}

func (*EnforceSwitchStyleRule) seekDefaultCase(body *ast.BlockStmt) (defaultClause *ast.CaseClause, isLast bool) {
	var last *ast.CaseClause
	for _, stmt := range body.List {
		cc, _ := stmt.(*ast.CaseClause)
		last = cc
		if cc.List == nil {
			defaultClause = cc
		}
	}

	return defaultClause, defaultClause == last
}

func (*EnforceSwitchStyleRule) allBranchesEndWithJumpStmt(body *ast.BlockStmt) bool {
	for _, stmt := range body.List {
		caseClause := stmt.(*ast.CaseClause)

		caseBody := caseClause.Body
		if caseBody == nil {
			return false
		}

		lastStmt := caseBody[len(caseBody)-1]

		if _, ok := lastStmt.(*ast.ReturnStmt); ok {
			continue
		}

		if jump, ok := lastStmt.(*ast.BranchStmt); ok && jump.Tok == token.BREAK {
			continue
		}

		return false
	}

	return true
}

// Name returns the revive rule name "enforce-switch-style".
func (*EnforceSwitchStyleRule) Name() string {
	return "enforce-switch-style"
}
