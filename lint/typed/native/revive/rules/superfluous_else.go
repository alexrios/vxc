package rules

import (
	"fmt"
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/ifelse"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// SuperfluousElseRule lints given else constructs.
type SuperfluousElseRule struct {
	preserveScope bool
}

var _ lint.ConfigurableRule = (*SuperfluousElseRule)(nil)

// Configure validates the rule configuration, and configures the rule accordingly.
func (e *SuperfluousElseRule) Configure(arguments lint.Arguments) error {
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
func (e *SuperfluousElseRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, e, args)
}

// NewVisitor creates a visitor that checks for else clauses that can be removed.
func (e *SuperfluousElseRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	return ifelse.NewVisitor(e.checkIfElse, ifelse.TargetElse, ifelse.Args{
		PreserveScope: e.preserveScope,
	})
}

// Name returns the rule name.
func (*SuperfluousElseRule) Name() string {
	return "superfluous-else"
}

func (e *SuperfluousElseRule) checkIfElse(chain ifelse.Chain) (string, bool) {
	if !chain.HasElse {
		return "", false
	}

	if !chain.If.Deviates() {

		return "", false
	}

	if chain.HasPriorNonDeviating {

		return "", false
	}

	if chain.If.Returns() {

		return "", false
	}

	if e.preserveScope && !chain.AtBlockEnd && (chain.HasInitializer || chain.Else.HasDecls()) {

		return "", false
	}

	return fmt.Sprintf("if block ends with %v, so drop this else and outdent its block", chain.If.LongString()), true
}
