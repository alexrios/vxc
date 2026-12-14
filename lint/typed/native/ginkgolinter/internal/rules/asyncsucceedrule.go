package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// AsyncSucceedRule checks functions polled with the Succeed matcher.
type AsyncSucceedRule struct{}

func (AsyncSucceedRule) isApply(gexp *expression.GomegaExpression) bool {
	return gexp.IsAsync() &&
		gexp.MatcherTypeIs(matcher.SucceedMatcherType) &&
		gexp.ActualArgTypeIs(actual.FuncSigArgType) &&
		!gexp.ActualArgTypeIs(actual.ErrorTypeArgType|actual.GomegaParamArgType|actual.TBParamArgType)
}

// Apply reports function signatures that Succeed cannot handle.
func (r AsyncSucceedRule) Apply(gexp *expression.GomegaExpression, _ config.Config, reportBuilder *reports.Builder) bool {
	if r.isApply(gexp) {
		if gexp.ActualArgTypeIs(actual.MultiRetsArgType) {
			reportBuilder.AddIssue(false, "Success matcher does not support multiple values")
		} else {

			reportBuilder.AddIssue(false, "Success matcher only support a single error value, or function with Gomega as its first parameter")
		}
	}

	return false
}
