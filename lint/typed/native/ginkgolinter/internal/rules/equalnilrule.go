package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// EqualNilRule prefers the dedicated nil matcher to equality with nil.
type EqualNilRule struct{}

func (r EqualNilRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	return !config.SuppressNil &&
		gexp.MatcherTypeIs(matcher.EqualValueMatcherType)
}

// Apply replaces Equal(nil) with BeNil().
func (r EqualNilRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}

	gexp.SetMatcherBeNil()

	reportBuilder.AddIssue(true, wrongNilWarningTemplate)

	return true
}
