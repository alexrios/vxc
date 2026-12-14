package model

import "golang.org/x/tools/go/analysis"

// AnalysisContext provides contextual information about the running analysis.
type AnalysisContext struct {
	Config Config

	InspectorResult *InspectorResult

	Pass *analysis.Pass
}

// Checker defines a rule checker.
type Checker interface {
	GetCoveredRules() RuleSet

	Apply(actx *AnalysisContext) error
}
