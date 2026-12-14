package ssautil

import (
	"errors"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
)

var (
	errNoSSAResult    = errors.New("no SSA result found in the analysis pass")
	errInvalidSSAType = errors.New("the analysis pass result is not of type SSA")
)

// SSAAnalyzerResult is what an SSA analyzer reads of its package: the SSA form and the shared cache.
// SSAAnalyzerResult is what an SSA analyzer reads of its package: the SSA form and the shared cache.
type SSAAnalyzerResult struct {
	SSA    *buildssa.SSA
	Shared *packageAnalysisCache
}

// GetSSAResult returns the SSAAnalyzerResult the pass holds as its buildssa result.
func GetSSAResult(pass *analysis.Pass) (*SSAAnalyzerResult, error) {
	result, ok := pass.ResultOf[buildssa.Analyzer]
	if !ok {
		return nil, errNoSSAResult
	}
	ssaResult, ok := result.(*SSAAnalyzerResult)
	if !ok {
		return nil, errInvalidSSAType
	}
	return ssaResult, nil
}
