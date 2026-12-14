package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/actual"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/matcher"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const comparePointerToValue = "comparing a pointer to a value will always fail"

// ComparePointerRule detects assertions that compare a pointer with a value.
type ComparePointerRule struct{}

func (r ComparePointerRule) isApplied(gexp *expression.GomegaExpression) bool {
	actl, ok := gexp.GetActualArg().(*actual.RegularArgPayload)
	if !ok {
		return false
	}

	return actl.IsPointer()
}

// Apply wraps the matcher in HaveValue to compare the pointed-to value.
func (r ComparePointerRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp) {
		return false
	}

	switch mtchr := gexp.GetMatcherInfo().(type) {
	case *matcher.EqualMatcher:
		if mtchr.IsPointer() || mtchr.IsInterface() {
			return false
		}

	case *matcher.BeEquivalentToMatcher:
		if mtchr.IsPointer() || mtchr.IsInterface() || mtchr.IsNil() {
			return false
		}

	case *matcher.BeIdenticalToMatcher:
		if mtchr.IsPointer() || mtchr.IsInterface() || mtchr.IsNil() {
			return false
		}

	case *matcher.EqualNilMatcher:
		return false

	case *matcher.BeTrueMatcher,
		*matcher.BeFalseMatcher,
		*matcher.BeNumericallyMatcher,
		*matcher.EqualTrueMatcher,
		*matcher.EqualFalseMatcher:

	default:
		return false
	}

	getMatcherOnlyRules().Apply(gexp, config, reportBuilder)

	gexp.SetMatcherHaveValue()
	reportBuilder.AddIssue(true, comparePointerToValue)

	return true
}
