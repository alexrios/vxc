// Package checkers is the testifylint checkers of github.com/Antonboom/testifylint v1.6.4.
package checkers

import (
	"fmt"
	"strconv"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/testify"
)

// BlankImport detects ineffective blank imports of Testify packages.
type BlankImport struct{}

// NewBlankImport creates the "blank-import" checker.
func NewBlankImport() BlankImport { return BlankImport{} }

// Name returns the testifylint checker name "blank-import".
func (BlankImport) Name() string { return "blank-import" }

// Check reports Testify imports named _ across the package.
func (checker BlankImport) Check(pass *analysis.Pass, _ *inspector.Inspector) (diagnostics []analysis.Diagnostic) {
	for _, file := range pass.Files {
		for _, imp := range file.Imports {
			if imp.Name == nil || imp.Name.Name != "_" {
				continue
			}

			pkg, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if _, ok := packagesNotIntendedForBlankImport[pkg]; !ok {
				continue
			}

			msg := fmt.Sprintf("avoid blank import of %s as it does nothing", pkg)
			diagnostics = append(diagnostics, *newDiagnostic(checker.Name(), imp, msg))
		}
	}
	return diagnostics
}

var packagesNotIntendedForBlankImport = map[string]struct{}{
	testify.ModulePath:     {},
	testify.AssertPkgPath:  {},
	testify.HTTPPkgPath:    {},
	testify.MockPkgPath:    {},
	testify.RequirePkgPath: {},
	testify.SuitePkgPath:   {},
}
