package checkers

import (
	"fmt"
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// FloatCompare detects exact equality checks on floating-point values.
type FloatCompare struct{}

// NewFloatCompare creates the "float-compare" checker.
func NewFloatCompare() FloatCompare { return FloatCompare{} }

// Name returns the testifylint checker name "float-compare".
func (FloatCompare) Name() string { return "float-compare" }

// Check suggests InEpsilon or InDelta for assertions that compare floats exactly.
func (checker FloatCompare) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	invalid := func() bool {
		switch call.Fn.NameFTrimmed {
		case "Equal", "EqualValues", "Exactly":
			return len(call.Args) > 1 && (isFloat(pass, call.Args[0]) || isFloat(pass, call.Args[1]))

		case "True":
			return len(call.Args) > 0 && isComparisonWithFloat(pass, call.Args[0], token.EQL)

		case "False":
			return len(call.Args) > 0 && isComparisonWithFloat(pass, call.Args[0], token.NEQ)
		}
		return false
	}()

	if invalid {
		format := "use %s.InEpsilon (or InDelta)"
		if call.Fn.IsFmt {
			format = "use %s.InEpsilonf (or InDeltaf)"
		}
		return newDiagnostic(checker.Name(), call, fmt.Sprintf(format, call.SelectorXStr))
	}
	return nil
}
