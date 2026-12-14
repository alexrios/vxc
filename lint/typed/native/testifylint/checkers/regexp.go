package checkers

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// Regexp detects redundant regular expression compilation in assertions.
type Regexp struct{}

// NewRegexp creates the "regexp" checker.
func NewRegexp() Regexp { return Regexp{} }

// Name returns the testifylint checker name "regexp".
func (Regexp) Name() string { return "regexp" }

// Check suggests passing the pattern directly to Regexp or NotRegexp.
func (checker Regexp) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	switch call.Fn.NameFTrimmed {
	default:
		return nil
	case "Regexp", "NotRegexp":
	}

	if len(call.Args) < 1 {
		return nil
	}

	ce, ok := call.Args[0].(*ast.CallExpr)
	if !ok || len(ce.Args) != 1 {
		return nil
	}

	if isRegexpMustCompileCall(pass, ce) {
		return newRemoveMustCompileDiagnostic(pass, checker.Name(), call, ce, ce.Args[0])
	}
	return nil
}
