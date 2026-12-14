package checkers

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// SuiteSubtestRun prefers the suite's Run method for subtests.
type SuiteSubtestRun struct{}

// NewSuiteSubtestRun creates the "suite-subtest-run" checker.
func NewSuiteSubtestRun() SuiteSubtestRun { return SuiteSubtestRun{} }

// Name returns the testifylint checker name "suite-subtest-run".
func (SuiteSubtestRun) Name() string { return "suite-subtest-run" }

// Check reports subtests started through the suite's testing.T.
func (checker SuiteSubtestRun) Check(pass *analysis.Pass, insp *inspector.Inspector) (diagnostics []analysis.Diagnostic) {
	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node) {
		ce := node.(*ast.CallExpr)

		se, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		if !isIdentWithName("Run", se.Sel) {
			return
		}

		tCall, ok := se.X.(*ast.CallExpr)
		if !ok {
			return
		}
		tCallSel, ok := tCall.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		if !isIdentWithName("T", tCallSel.Sel) {
			return
		}

		if implementsTestifySuite(pass, tCallSel.X) && implementsTestingT(pass, tCall) {
			msg := fmt.Sprintf("use %s.Run to run subtest", analysisutil.NodeString(pass.Fset, tCallSel.X))
			diagnostics = append(diagnostics, *newDiagnostic(checker.Name(), ce, msg))
		}
	})
	return diagnostics
}
