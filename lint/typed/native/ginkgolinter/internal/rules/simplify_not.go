package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// SimplifyNotRule prefers negating the assertion method to wrapping the matcher in Not.
type SimplifyNotRule struct{}

// Apply reports a Not matcher when the configuration requires ToNot.
func (r *SimplifyNotRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}
	reportBuilder.AddIssue(true, "simplify negation by removing the 'Not' matcher")
	return true
}

func (r *SimplifyNotRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	return config.ForeToNot && gexp.GetMatcher().HasNotMatcher()
}
