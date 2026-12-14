package checkers

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// SuiteExtraAssertCallMode selects how suite methods should access assertions.
type SuiteExtraAssertCallMode int

const (
	// SuiteExtraAssertCallModeRemove favors calling assertion methods directly on the suite.
	SuiteExtraAssertCallModeRemove SuiteExtraAssertCallMode = iota
	// SuiteExtraAssertCallModeRequire requires an explicit Assert() before the assertion method.
	SuiteExtraAssertCallModeRequire
)

// DefaultSuiteExtraAssertCallMode selects removal of redundant Assert() calls by default.
const DefaultSuiteExtraAssertCallMode = SuiteExtraAssertCallModeRemove

// SuiteExtraAssertCall enforces a consistent style for accessing suite assertions.
type SuiteExtraAssertCall struct {
	mode SuiteExtraAssertCallMode
}

// NewSuiteExtraAssertCall creates a checker that suggests removing explicit Assert() calls.
func NewSuiteExtraAssertCall() *SuiteExtraAssertCall {
	return &SuiteExtraAssertCall{mode: DefaultSuiteExtraAssertCallMode}
}

// Name returns the testifylint checker name "suite-extra-assert-call".
func (SuiteExtraAssertCall) Name() string { return "suite-extra-assert-call" }

// SetMode selects whether to require or remove explicit Assert() calls on the suite.
func (checker *SuiteExtraAssertCall) SetMode(m SuiteExtraAssertCallMode) *SuiteExtraAssertCall {
	checker.mode = m
	return checker
}

// Check suggests adding or removing an explicit Assert() call according to the selected mode.
func (checker SuiteExtraAssertCall) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	if call.IsPkg {
		return nil
	}

	switch checker.mode {
	case SuiteExtraAssertCallModeRequire:
		x, ok := call.Selector.X.(*ast.Ident)
		if !ok || x == nil || !implementsTestifySuite(pass, x) {
			return nil
		}

		msg := fmt.Sprintf("use an explicit %s.Assert().%s", analysisutil.NodeString(pass.Fset, x), call.Fn.Name)
		return newDiagnostic(checker.Name(), call, msg, analysis.SuggestedFix{
			Message: "Add `Assert()` call",
			TextEdits: []analysis.TextEdit{{
				Pos:     x.End(),
				End:     x.End(),
				NewText: []byte(".Assert()"),
			}},
		})

	case SuiteExtraAssertCallModeRemove:
		x, ok := call.Selector.X.(*ast.CallExpr)
		if !ok {
			return nil
		}

		se, ok := x.Fun.(*ast.SelectorExpr)
		if !ok || se == nil || !implementsTestifySuite(pass, se.X) {
			return nil
		}
		if se.Sel == nil || se.Sel.Name != "Assert" {
			return nil
		}

		msg := fmt.Sprintf("need to simplify the assertion to %s.%s", analysisutil.NodeString(pass.Fset, se.X), call.Fn.Name)
		return newDiagnostic(checker.Name(), call, msg, analysis.SuggestedFix{
			Message: "Remove `Assert()` call",
			TextEdits: []analysis.TextEdit{{
				Pos:     se.Sel.Pos(),
				End:     x.End() + 1,
				NewText: []byte(""),
			}},
		})
	}

	return nil
}
