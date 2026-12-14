package checkers

import (
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// EqualValues detects equality assertions that need no type conversion.
type EqualValues struct{}

// NewEqualValues creates the "equal-values" checker.
func NewEqualValues() EqualValues { return EqualValues{} }

// Name returns the testifylint checker name "equal-values".
func (EqualValues) Name() string { return "equal-values" }

// Check suggests Equal or NotEqual when the compared values have the same concrete type.
func (checker EqualValues) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	assrn := call.Fn.NameFTrimmed
	switch assrn {
	default:
		return nil
	case "EqualValues", "NotEqualValues":
	}

	if len(call.Args) < 2 {
		return nil
	}
	first, second := call.Args[0], call.Args[1]

	if isFunc(pass, first) || isFunc(pass, second) {

		return nil
	}

	ft, st := pass.TypesInfo.TypeOf(first), pass.TypesInfo.TypeOf(second)
	if !types.Identical(ft, st) {
		return nil
	}

	if isEmptyInterfaceType(ft) || isEmptyInterfaceType(st) {

		return nil
	}

	proposed := strings.TrimSuffix(assrn, "Values")
	return newUseFunctionDiagnostic(checker.Name(), call, proposed)
}
