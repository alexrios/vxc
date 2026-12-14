// Package testableexamples is the testableexamples analyzer of github.com/maratori/testableexamples v1.0.1, owned by vxc:
// it reports an example in a test file that has no output comment, so go test cannot check it.
package testableexamples

import (
	"go/ast"
	"go/doc"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer is testableexamples with no settings.
var Analyzer = New()

// New returns the analyzer that reports each example of a _test.go file whose output is missing.
func New() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "testableexamples",
		Doc:  "linter checks if examples are testable (have an expected output)",
		Run: func(pass *analysis.Pass) (any, error) {
			testFiles := make([]*ast.File, 0, len(pass.Files))
			for _, file := range pass.Files {
				fileName := pass.Fset.File(file.Pos()).Name()
				if strings.HasSuffix(fileName, "_test.go") {
					testFiles = append(testFiles, file)
				}
			}
			for _, example := range doc.Examples(testFiles...) {
				if example.Output == "" && !example.EmptyOutput {
					pass.Reportf(example.Code.Pos(), "missing output for example, go test can't validate it")
				}
			}
			return nil, nil
		},
	}
}
