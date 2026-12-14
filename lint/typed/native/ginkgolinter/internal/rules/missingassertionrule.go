package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegainfo"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const missingAssertionMessage = `%q: missing assertion method. Expected %s`

// MissingAssertionRule detects Gomega calls without an assertion method.
type MissingAssertionRule struct{}

func (r MissingAssertionRule) isApplied(gexp *expression.GomegaExpression) bool {
	return gexp.IsMissingAssertion()
}

// Apply reports the missing method and lists the methods allowed for the call.
func (r MissingAssertionRule) Apply(gexp *expression.GomegaExpression, _ config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	actualMethodName := gexp.GetActualFuncName()
	reportBuilder.AddIssue(false, missingAssertionMessage, actualMethodName, gomegainfo.GetAllowedAssertionMethods(actualMethodName))

	return true
}
