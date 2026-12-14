package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const valueInEventually = "use a function call in %[1]s. This actually checks nothing, because %[1]s receives the function returned value, instead of function itself, and this value is never changed"

// AsyncFuncCallRule detects asynchronous assertions that poll a fixed result.
type AsyncFuncCallRule struct{}

func (r AsyncFuncCallRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	if config.SuppressAsync || !gexp.IsAsync() {
		return false
	}

	if asyncArg := gexp.GetAsyncActualArg(); asyncArg != nil {
		return !asyncArg.IsValid()
	}

	return false
}

// Apply suggests passing the function and supplying its arguments with WithArguments.
func (r AsyncFuncCallRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if r.isApplied(gexp, config) {
		gexp.AppendWithArgsToActual()

		reportBuilder.AddIssue(true, valueInEventually, gexp.GetActualFuncName())
	}
	return false
}
