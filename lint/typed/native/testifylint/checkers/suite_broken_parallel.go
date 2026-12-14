package checkers

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// SuiteBrokenParallel detects unsupported parallel tests in Testify suites.
type SuiteBrokenParallel struct{}

// NewSuiteBrokenParallel creates the "suite-broken-parallel" checker.
func NewSuiteBrokenParallel() SuiteBrokenParallel { return SuiteBrokenParallel{} }

// Name returns the testifylint checker name "suite-broken-parallel".
func (SuiteBrokenParallel) Name() string { return "suite-broken-parallel" }

// Check suggests removing Parallel calls in suite tests and subtests.
func (checker SuiteBrokenParallel) Check(pass *analysis.Pass, insp *inspector.Inspector) (diagnostics []analysis.Diagnostic) {
	const report = "testify v1 does not support suite's parallel tests and subtests"

	insp.WithStack([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return false
		}
		ce := node.(*ast.CallExpr)

		se, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if !isIdentWithName("Parallel", se.Sel) {
			return true
		}
		if !implementsTestingT(pass, se.X) {
			return true
		}

		for i := len(stack) - 2; i >= 0; i-- {
			fd, ok := stack[i].(*ast.FuncDecl)
			if !ok {
				continue
			}

			if !isSuiteMethod(pass, fd) {
				continue
			}

			nextLine := pass.Fset.Position(ce.Pos()).Line + 1
			d := newDiagnostic(checker.Name(), ce, report, analysis.SuggestedFix{
				Message: fmt.Sprintf("Remove `%s` call", analysisutil.NodeString(pass.Fset, ce)),
				TextEdits: []analysis.TextEdit{
					{
						Pos:     ce.Pos(),
						End:     pass.Fset.File(ce.Pos()).LineStart(nextLine),
						NewText: []byte(""),
					},
				},
			})

			diagnostics = append(diagnostics, *d)
			return false
		}

		return true
	})
	return diagnostics
}
