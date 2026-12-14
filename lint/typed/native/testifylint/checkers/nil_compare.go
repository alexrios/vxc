package checkers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// NilCompare prefers dedicated nil assertions to equality checks.
type NilCompare struct{}

// NewNilCompare creates the "nil-compare" checker.
func NewNilCompare() NilCompare { return NilCompare{} }

// Name returns the testifylint checker name "nil-compare".
func (NilCompare) Name() string { return "nil-compare" }

// Check suggests Nil or NotNil when one operand is nil.
func (checker NilCompare) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	if len(call.Args) < 2 {
		return nil
	}

	survivingArg, ok := xorNil(call.Args[0], call.Args[1])
	if !ok {
		return nil
	}

	var proposedFn string

	switch call.Fn.NameFTrimmed {
	case "Equal", "EqualValues", "Exactly":
		proposedFn = "Nil"
	case "NotEqual", "NotEqualValues":
		proposedFn = "NotNil"
	default:
		return nil
	}

	return newUseFunctionDiagnostic(checker.Name(), call, proposedFn,
		analysis.TextEdit{
			Pos:     call.Args[0].Pos(),
			End:     call.Args[1].End(),
			NewText: analysisutil.NodeBytes(pass.Fset, survivingArg),
		})
}
