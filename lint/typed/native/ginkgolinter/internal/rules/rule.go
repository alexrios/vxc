// Package rules checks synchronous and asynchronous Gomega assertions.
package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

// Rule checks a Gomega expression and returns true from Apply to stop subsequent checks.
type Rule interface {
	Apply(*expression.GomegaExpression, config.Config, *reports.Builder) bool
}

var rules = Rules{
	&ForceExpectToRule{},
	&LenRule{},
	&CapRule{},
	&ComparisonRule{},
	&NilCompareRule{},
	&ComparePointerRule{},
	&ErrorEqualNilRule{},
	&MatchErrorRule{},
	getMatcherOnlyRules(),
	&EqualDifferentTypesRule{},
	&HaveOccurredRule{},
	&SucceedRule{},
	&AssertionDescriptionRule{},
}

var asyncRules = Rules{
	&AsyncFuncCallRule{},
	&AsyncTimeIntervalsRule{},
	&ErrorEqualNilRule{},
	&MatchErrorRule{},
	&AsyncSucceedRule{},
	&AssertionDescriptionRule{},
	getMatcherOnlyRules(),
}

// GetRules returns the ordered rules for synchronous assertions.
func GetRules() Rules {
	return rules
}

// GetAsyncRules returns the ordered rules for Eventually and Consistently assertions.
func GetAsyncRules() Rules {
	return asyncRules
}

// Rules groups checks in the order they run on a Gomega expression.
type Rules []Rule

// Apply runs the rules in order and returns true as soon as a rule requests a stop.
func (r Rules) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	for _, rule := range r {
		if rule.Apply(gexp, config, reportBuilder) {
			return true
		}
	}

	return false
}

var missingAssertionRule = MissingAssertionRule{}

// GetMissingAssertionRule returns the check for calls that lack an assertion method.
func GetMissingAssertionRule() Rule {
	return missingAssertionRule
}
