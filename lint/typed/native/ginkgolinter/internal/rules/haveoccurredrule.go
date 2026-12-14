package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// HaveOccurredRule checks that HaveOccurred matches an error.
type HaveOccurredRule struct{}

func (r HaveOccurredRule) isApplied(gexp *expression.GomegaExpression) bool {
	return gexp.MatcherTypeIs(matcher.HaveOccurredMatcherType)
}

// Apply reports non-errors and can suggest Succeed for calls that return errors.
func (r HaveOccurredRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	if !gexp.ActualArgTypeIs(actual.ErrorTypeArgType) {
		reportBuilder.AddIssue(false, "asserting a non-error type with HaveOccurred matcher")
		return true
	}

	if config.ForceSucceedForFuncs {
		if errPayload, ok := gexp.GetActualArg().(*actual.ErrPayload); ok && errPayload.IsFunc() {
			gexp.ReverseAssertionFuncLogic()
			gexp.SetMatcherSucceed()
			reportBuilder.AddIssue(true, "prefer using the Succeed matcher for error function, instead of HaveOccurred")
			return true
		}
	}

	return false
}
