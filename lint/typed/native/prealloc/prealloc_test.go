package prealloc

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestBoundsAreNotRewrittenInTheSyntaxTree(t *testing.T) {
	twice := &analysis.Analyzer{
		Name: "prealloc",
		Doc:  "runs the check twice over one syntax tree",
		Run: func(pass *analysis.Pass) (any, error) {
			Check(pass, true, true, true)
			Check(pass, true, true, true)
			return nil, nil
		},
	}
	analysistest.Run(t, analysistest.TestData(), twice, "minmax")
}
