package model

import (
	"golang.org/x/tools/go/analysis"
)

// Analyzer implements the godoc-lint analyzer.
type Analyzer interface {
	GetAnalyzer() *analysis.Analyzer
}
