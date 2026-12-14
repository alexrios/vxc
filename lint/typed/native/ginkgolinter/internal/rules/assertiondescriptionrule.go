package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const assertionDescriptionWarning = "missing assertion description"

// AssertionDescriptionRule checks whether Gomega assertions include a description.
type AssertionDescriptionRule struct{}

// Apply reports a missing description when the configuration requires one.
func (r *AssertionDescriptionRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}

	reportBuilder.AddIssue(false, assertionDescriptionWarning)
	return true
}

func (r *AssertionDescriptionRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	if !config.ForceAssertionDescription {
		return false
	}

	return !gexp.HasDescription()
}
