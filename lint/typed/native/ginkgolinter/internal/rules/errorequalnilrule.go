package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// ErrorEqualNilRule prefers error matchers to nil matchers on errors.
type ErrorEqualNilRule struct{}

func (ErrorEqualNilRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	if config.SuppressErr {
		return false
	}

	if !gexp.IsAsync() && gexp.ActualArgTypeIs(actual.FuncSigArgType) {
		return false
	}

	return gexp.ActualArgTypeIs(actual.ErrorTypeArgType) &&
		gexp.MatcherTypeIs(matcher.BeNilMatcherType|matcher.EqualNilMatcherType)
}

// Apply replaces nil checks on errors with Succeed or HaveOccurred.
func (r ErrorEqualNilRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}

	if v, ok := gexp.GetActualArg().(value.Valuer); ok && v.IsFunc() && !gexp.ActualArgTypeIs(actual.ErrorMethodArgType) || gexp.ActualArgTypeIs(actual.ErrFuncActualArgType) {
		gexp.SetMatcherSucceed()
	} else {
		gexp.ReverseAssertionFuncLogic()
		gexp.SetMatcherHaveOccurred()
	}

	reportBuilder.AddIssue(true, wrongErrWarningTemplate)

	return true
}
