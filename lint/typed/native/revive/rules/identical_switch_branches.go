package rules

import (
	"fmt"
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IdenticalSwitchBranchesRule detects duplicate switch case bodies.
type IdenticalSwitchBranchesRule struct {
	allowIdenticalDefault bool
}

var _ lint.ConfigurableRule = (*IdenticalSwitchBranchesRule)(nil)

// Configure sets whether default may duplicate another case.
func (r *IdenticalSwitchBranchesRule) Configure(arguments lint.Arguments) error {
	r.allowIdenticalDefault = false

	if len(arguments) < 1 {
		return nil
	}

	argKV, ok := arguments[0].(map[string]any)
	if !ok {
		return fmt.Errorf("invalid argument to the %s rule. Expecting a k,v map, got %T", r.Name(), arguments[0])
	}

	for k, v := range argKV {
		switch {
		case isRuleOption(k, "allowIdenticalDefault"):
			allow, ok := v.(bool)
			if !ok {
				return fmt.Errorf("invalid configuration value for %q in %s rule; need bool but got %T", k, r.Name(), v)
			}
			r.allowIdenticalDefault = allow
		default:
			return fmt.Errorf(`invalid argument %q for rule %s; expected "allow-identical-default"`, k, r.Name())
		}
	}

	return nil
}

// Apply reports the locations of switch clauses with matching bodies.
func (r *IdenticalSwitchBranchesRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "identical-switch-branches".
func (r *IdenticalSwitchBranchesRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	getStmtLine := func(s ast.Stmt) int {
		return file.ToPosition(s.Pos()).Line
	}

	w := &lintIdenticalSwitchBranches{
		getStmtLine:           getStmtLine,
		onFailure:             onFailure,
		allowIdenticalDefault: r.allowIdenticalDefault,
	}
	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "identical-switch-branches".
func (*IdenticalSwitchBranchesRule) Name() string {
	return "identical-switch-branches"
}

type lintIdenticalSwitchBranches struct {
	getStmtLine           func(ast.Stmt) int
	onFailure             func(lint.Failure)
	allowIdenticalDefault bool
}

func (w *lintIdenticalSwitchBranches) Visit(node ast.Node) ast.Visitor {
	switchStmt, ok := node.(*ast.SwitchStmt)
	if !ok {
		return w
	}

	if switchStmt.Tag == nil {
		return w
	}

	doesFallthrough := func(stmts []ast.Stmt) bool {
		if len(stmts) == 0 {
			return false
		}

		ft, ok := stmts[len(stmts)-1].(*ast.BranchStmt)
		return ok && ft.Tok == token.FALLTHROUGH
	}

	isDefault := func(cc *ast.CaseClause) bool { return cc.List == nil }

	hashes := map[string]int{}
	for _, cc := range switchStmt.Body.List {
		caseClause := cc.(*ast.CaseClause)
		if doesFallthrough(caseClause.Body) {
			continue
		}

		if w.allowIdenticalDefault && isDefault(caseClause) {

			ast.Walk(w, &ast.BlockStmt{List: caseClause.Body})
			continue
		}
		branch := &ast.BlockStmt{
			List: caseClause.Body,
		}
		hash := astutils.GoFmt(branch)
		branchLine := w.getStmtLine(caseClause)
		if matchLine, ok := hashes[hash]; ok {
			w.onFailure(lint.Failure{
				Confidence: 1.0,
				Node:       node,
				Category:   lint.FailureCategoryLogic,
				Failure:    fmt.Sprintf(`"switch" with identical branches (lines %d and %d)`, matchLine, branchLine),
			})
		}

		hashes[hash] = branchLine
		ast.Walk(w, branch)
	}

	return nil
}
