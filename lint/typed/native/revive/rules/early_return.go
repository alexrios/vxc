package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/ifelse"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// EarlyReturnRule suggests reversing conditions to reduce nesting.
type EarlyReturnRule struct {
	preserveScope bool

	allowJump bool
}

var _ lint.ConfigurableRule = (*EarlyReturnRule)(nil)

// Configure sets the scope and jump restrictions on suggested rewrites.
func (e *EarlyReturnRule) Configure(arguments lint.Arguments) error {
	e.preserveScope = false
	e.allowJump = false

	for _, arg := range arguments {
		sarg, ok := arg.(string)
		if !ok {
			continue
		}
		switch {
		case isRuleOption(sarg, "preserveScope"):
			e.preserveScope = true
		case isRuleOption(sarg, "allowJump"):
			e.allowJump = true
		}
	}
	return nil
}

// Apply reports branches that an early exit could simplify.
func (e *EarlyReturnRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, e, args)
}

// NewVisitor returns the AST visitor and failure collector for "early-return".
func (e *EarlyReturnRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	return ifelse.NewVisitor(e.checkIfElse, ifelse.TargetIf, ifelse.Args{
		PreserveScope: e.preserveScope,
		AllowJump:     e.allowJump,
	})
}

// Name returns the revive rule name "early-return".
func (*EarlyReturnRule) Name() string {
	return "early-return"
}

func (e *EarlyReturnRule) checkIfElse(chain ifelse.Chain) (string, bool) {
	if chain.HasElse {
		if !chain.Else.Deviates() {

			return "", false
		}
	} else if !e.allowJump || !chain.AtBlockEnd || !chain.BlockEndKind.Deviates() || chain.If.IsShort() {

		return "", false
	}

	if chain.HasPriorNonDeviating && !chain.If.IsEmpty() {

		return "", false
	}

	if chain.HasElse && chain.If.Deviates() {

		return "", false
	}

	if e.preserveScope && !chain.AtBlockEnd && (chain.HasInitializer || chain.If.HasDecls()) {

		return "", false
	}

	if !chain.HasElse {
		return fmt.Sprintf("if c { ... } can be rewritten if !c { %v } ... to reduce nesting", chain.BlockEndKind), true
	}

	if chain.If.IsEmpty() {
		return fmt.Sprintf("if c { } else %[1]v can be simplified to if !c %[1]v", chain.Else), true
	}
	return fmt.Sprintf("if c { ... } else %[1]v can be simplified to if !c %[1]v ...", chain.Else), true
}
