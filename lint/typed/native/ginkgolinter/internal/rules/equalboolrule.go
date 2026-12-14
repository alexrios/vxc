package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const wrongBoolWarningTemplate = "wrong boolean assertion"

// EqualBoolRule prefers boolean matchers to equality checks against boolean literals.
type EqualBoolRule struct{}

func (r EqualBoolRule) isApplied(gexp *expression.GomegaExpression) bool {
	return gexp.MatcherTypeIs(matcher.EqualBoolValueMatcherType)
}

// Apply replaces boolean equality matchers with BeTrue or BeFalse.
func (r EqualBoolRule) Apply(gexp *expression.GomegaExpression, _ config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	if gexp.MatcherTypeIs(matcher.BoolValueTrue) {
		gexp.SetMatcherBeTrue()
	} else {
		if gexp.IsNegativeAssertion() {
			gexp.ReverseAssertionFuncLogic()
			gexp.SetMatcherBeTrue()
		} else {
			gexp.SetMatcherBeFalse()
		}
	}

	reportBuilder.AddIssue(true, wrongBoolWarningTemplate)
	return true
}
