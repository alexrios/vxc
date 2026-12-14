package rules

import (
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const wrongCompareWarningTemplate = "wrong comparison assertion"

// ComparisonRule prefers Gomega matchers to assertions on comparison results.
type ComparisonRule struct{}

func (r ComparisonRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	if config.SuppressCompare {
		return false
	}

	return gexp.ActualArgTypeIs(actual.ComparisonActualArgType)
}

// Apply moves the comparison from the actual argument into a suitable matcher.
func (r ComparisonRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}

	actl, ok := gexp.GetActualArg().(actual.ComparisonActualPayload)
	if !ok {
		return false
	}

	switch actl.GetOp() {
	case token.EQL:
		r.handleEqualComparison(gexp, actl)

	case token.NEQ:
		gexp.ReverseAssertionFuncLogic()
		r.handleEqualComparison(gexp, actl)
	case token.GTR, token.GEQ, token.LSS, token.LEQ:
		if !actl.GetRight().IsValueNumeric() {
			return false
		}

		gexp.SetMatcherBeNumerically(actl.GetOp(), actl.GetRight().GetValueExpr())

	default:
		return false
	}

	if gexp.MatcherTypeIs(matcher.BoolValueFalse) {
		gexp.ReverseAssertionFuncLogic()
	}

	gexp.ReplaceActual(actl.GetLeft().GetValueExpr())

	reportBuilder.AddIssue(true, wrongCompareWarningTemplate)
	return true
}

func (r ComparisonRule) handleEqualComparison(gexp *expression.GomegaExpression, actual actual.ComparisonActualPayload) {
	if actual.GetRight().IsValueZero() {
		gexp.SetMatcherBeZero()
	} else {
		left := actual.GetLeft()
		arg := actual.GetRight().GetValueExpr()
		if left.IsInterface() || left.IsPointer() {
			gexp.SetMatcherBeIdenticalTo(arg)
		} else {
			gexp.SetMatcherEqual(arg)
		}
	}
}
