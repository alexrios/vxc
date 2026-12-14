package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// SucceedRule checks Succeed matchers in synchronous assertions.
type SucceedRule struct{}

func (r SucceedRule) isApplied(gexp *expression.GomegaExpression) bool {
	return !gexp.IsAsync() && gexp.MatcherTypeIs(matcher.SucceedMatcherType)
}

// Apply reports invalid results and can suggest HaveOccurred for error variables.
func (r SucceedRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	if !gexp.ActualArgTypeIs(actual.ErrorTypeArgType) {
		if gexp.IsActualTuple() && !gexp.ActualArgTypeIs(actual.ErrorMethodNoErrArgType) {
			reportBuilder.AddIssue(false, "the Success matcher does not support multiple values")
		} else {
			reportBuilder.AddIssue(false, "asserting a non-error type with Succeed matcher")
		}
		return true
	}

	if config.ForceSucceedForFuncs {
		if errPayload, ok := gexp.GetActualArg().(*actual.ErrPayload); ok && !errPayload.IsFunc() {
			gexp.ReverseAssertionFuncLogic()
			gexp.SetMatcherHaveOccurred()

			reportBuilder.AddIssue(true, "prefer using the HaveOccurred matcher for non-function error value, instead of Succeed")

			return true
		}
	}

	return false
}
