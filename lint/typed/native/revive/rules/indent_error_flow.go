package rules

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/ifelse"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// IndentErrorFlowRule prevents redundant else statements.
type IndentErrorFlowRule struct {
	preserveScope bool
}

var _ lint.ConfigurableRule = (*IndentErrorFlowRule)(nil)

// Configure validates the rule configuration, and configures the rule accordingly.
func (e *IndentErrorFlowRule) Configure(arguments lint.Arguments) error {
	e.preserveScope = false

	for _, arg := range arguments {
		sarg, ok := arg.(string)
		if !ok {
			continue
		}
		if isRuleOption(sarg, "preserveScope") {
			e.preserveScope = true
		}
	}
	return nil
}

// Apply applies the rule to given file.
func (e *IndentErrorFlowRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, e, args)
}

// NewVisitor creates a visitor that checks for redundant else branches after early exits.
func (e *IndentErrorFlowRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	return ifelse.NewVisitor(e.checkIfElse, ifelse.TargetElse, ifelse.Args{
		PreserveScope: e.preserveScope,
	})
}

// Name returns the rule name.
func (*IndentErrorFlowRule) Name() string {
	return "indent-error-flow"
}

func (e *IndentErrorFlowRule) checkIfElse(chain ifelse.Chain) (string, bool) {
	if !chain.HasElse {
		return "", false
	}

	if !chain.If.Deviates() {

		return "", false
	}

	if chain.HasPriorNonDeviating {

		return "", false
	}

	if !chain.If.Returns() {

		return "", false
	}

	if e.preserveScope && !chain.AtBlockEnd && (chain.HasInitializer || chain.Else.HasDecls()) {

		return "", false
	}

	return "if block ends with a return statement, so drop this else and outdent its block", true
}
