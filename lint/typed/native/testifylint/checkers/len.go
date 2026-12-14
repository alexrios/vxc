package checkers

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// Len detects equality assertions on collection lengths.
type Len struct{}

// NewLen creates the "len" checker.
func NewLen() Len { return Len{} }

// Name returns the testifylint checker name "len".
func (Len) Name() string { return "len" }

// Check suggests Len with the collection and its expected length.
func (checker Len) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	switch call.Fn.NameFTrimmed {
	case "Equal", "EqualValues", "Exactly":
		if len(call.Args) < 2 {
			return nil
		}

		a, b := call.Args[0], call.Args[1]
		return checker.checkArgs(call, pass, a, b, false)

	case "True":
		if len(call.Args) < 1 {
			return nil
		}

		be, ok := call.Args[0].(*ast.BinaryExpr)
		if !ok {
			return nil
		}
		if be.Op != token.EQL {
			return nil
		}
		return checker.checkArgs(call, pass, be.Y, be.X, true)
	}
	return nil
}

func (checker Len) checkArgs(call *CallMeta, pass *analysis.Pass, a, b ast.Expr, inverted bool) *analysis.Diagnostic {
	newUseLenDiagnostic := func(lenArg, expectedLen ast.Expr) *analysis.Diagnostic {
		const proposedFn = "Len"
		start, end := a.Pos(), b.End()
		if inverted {
			start, end = b.Pos(), a.End()
		}
		return newUseFunctionDiagnostic(checker.Name(), call, proposedFn,
			analysis.TextEdit{
				Pos:     start,
				End:     end,
				NewText: formatAsCallArgs(pass, lenArg, expectedLen),
			})
	}

	arg1, firstIsLen := isBuiltinLenCall(pass, a)
	arg2, secondIsLen := isBuiltinLenCall(pass, b)

	switch {
	case firstIsLen && secondIsLen:
		return newUseLenDiagnostic(arg2, a)

	case firstIsLen:
		if _, secondIsNum := isIntBasicLit(b); secondIsNum {
			return newUseLenDiagnostic(arg1, b)
		}

	case secondIsLen:
		return newUseLenDiagnostic(arg2, a)
	}

	return nil
}
