package checkers

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// Contains detects boolean assertions on strings.Contains.
type Contains struct{}

// NewContains creates the "contains" checker.
func NewContains() Contains { return Contains{} }

// Name returns the testifylint checker name "contains".
func (Contains) Name() string { return "contains" }

// Check suggests Contains or NotContains with the original string arguments.
func (checker Contains) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	if len(call.Args) < 1 {
		return nil
	}

	expr := call.Args[0]
	unpacked, isNeg := isNegation(expr)
	if isNeg {
		expr = unpacked
	}

	ce, ok := expr.(*ast.CallExpr)
	if !ok || len(ce.Args) != 2 {
		return nil
	}

	if !isStringsContainsCall(pass, ce) {
		return nil
	}

	var proposed string
	switch call.Fn.NameFTrimmed {
	default:
		return nil

	case "True":
		proposed = "Contains"
		if isNeg {
			proposed = "NotContains"
		}

	case "False":
		proposed = "NotContains"
		if isNeg {
			proposed = "Contains"
		}
	}

	return newUseFunctionDiagnostic(checker.Name(), call, proposed,
		analysis.TextEdit{
			Pos:     call.Args[0].Pos(),
			End:     call.Args[0].End(),
			NewText: formatAsCallArgs(pass, ce.Args[0], ce.Args[1]),
		})
}
