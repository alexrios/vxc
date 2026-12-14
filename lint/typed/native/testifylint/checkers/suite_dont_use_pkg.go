package checkers

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// SuiteDontUsePkg prefers suite methods to package-level assertions.
type SuiteDontUsePkg struct{}

// NewSuiteDontUsePkg creates the "suite-dont-use-pkg" checker.
func NewSuiteDontUsePkg() SuiteDontUsePkg { return SuiteDontUsePkg{} }

// Name returns the testifylint checker name "suite-dont-use-pkg".
func (SuiteDontUsePkg) Name() string { return "suite-dont-use-pkg" }

// Check suggests suite methods for assert or require calls that receive the suite's T().
func (checker SuiteDontUsePkg) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	if !call.IsPkg {
		return nil
	}

	args := call.ArgsRaw
	if len(args) < 2 {
		return nil
	}
	t := args[0]

	ce, ok := t.(*ast.CallExpr)
	if !ok {
		return nil
	}
	se, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if se.X == nil || !implementsTestifySuite(pass, se.X) {
		return nil
	}
	if se.Sel == nil || se.Sel.Name != "T" {
		return nil
	}
	rcv, ok := se.X.(*ast.Ident)
	if !ok {
		return nil
	}

	newSelector := rcv.Name
	if !call.IsAssert {
		newSelector += "." + "Require()"
	}

	msg := fmt.Sprintf("use %s.%s", newSelector, call.Fn.Name)
	return newDiagnostic(checker.Name(), call, msg, analysis.SuggestedFix{
		Message: fmt.Sprintf("Replace `%s` with `%s`", call.SelectorXStr, newSelector),
		TextEdits: []analysis.TextEdit{

			{
				Pos:     call.Selector.X.Pos(),
				End:     call.Selector.X.End(),
				NewText: []byte(newSelector),
			},

			{
				Pos:     t.Pos(),
				End:     args[1].Pos(),
				NewText: []byte(""),
			},
		},
	})
}
