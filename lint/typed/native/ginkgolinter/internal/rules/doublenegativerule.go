package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const doubleNegativeWarningTemplate = "avoid double negative assertion"

// DoubleNegativeRule detects negative assertions with a BeFalse matcher.
type DoubleNegativeRule struct{}

func (DoubleNegativeRule) isApplied(gexp *expression.GomegaExpression) bool {
	return gexp.MatcherTypeIs(matcher.BeFalseMatcherType) &&
		gexp.IsNegativeAssertion()
}

// Apply rewrites a negated BeFalse as a positive BeTrue assertion.
func (r DoubleNegativeRule) Apply(gexp *expression.GomegaExpression, _ config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	gexp.ReverseAssertionFuncLogic()
	gexp.SetMatcherBeTrue()

	reportBuilder.AddIssue(true, doubleNegativeWarningTemplate)

	return true
}
