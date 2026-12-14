package rules

import (
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
)

const forceExpectToTemplate = "must not use %s with %s"

// ForceExpectToRule enforces To and ToNot after Expect or ExpectWithOffset.
type ForceExpectToRule struct{}

func (ForceExpectToRule) isApplied(gexp *expression.GomegaExpression, config config.Config) bool {
	if !config.ForceExpectTo {
		return false
	}

	actlName := gexp.GetActualFuncName()
	return actlName == "Expect" || actlName == "ExpectWithOffset"
}

// Apply replaces Should and ShouldNot when the To style is required.
func (r ForceExpectToRule) Apply(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder) bool {
	if !r.isApplied(gexp, config) {
		return false
	}

	var newName string

	switch gexp.GetAssertFuncName() {
	case "Should":
		newName = "To"
	case "ShouldNot":
		newName = "ToNot"
	default:
		return false
	}

	gexp.ReplaceAssertionMethod(newName)
	reportBuilder.AddIssue(true, forceExpectToTemplate, gexp.GetActualFuncName(), gexp.GetOrigAssertFuncName())

	return false
}
