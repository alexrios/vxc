package checkers

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// Empty recognizes indirect tests for empty collections.
type Empty struct{}

// NewEmpty creates the "empty" checker.
func NewEmpty() Empty { return Empty{} }

// Name returns the testifylint checker name "empty".
func (Empty) Name() string { return "empty" }

// Check suggests Empty or NotEmpty for equivalent length and string checks.
func (checker Empty) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	if d := checker.checkEmpty(pass, call); d != nil {
		return d
	}
	return checker.checkNotEmpty(pass, call)
}

func (checker Empty) checkEmpty(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	newUseEmptyDiagnostic := func(replaceStart, replaceEnd token.Pos, replaceWith ast.Expr) *analysis.Diagnostic {
		const proposed = "Empty"
		return newUseFunctionDiagnostic(checker.Name(), call, proposed,
			analysis.TextEdit{
				Pos:     replaceStart,
				End:     replaceEnd,
				NewText: analysisutil.NodeBytes(pass.Fset, replaceWith),
			})
	}

	if len(call.Args) == 0 {
		return nil
	}
	a := call.Args[0]

	switch call.Fn.NameFTrimmed {
	case "Zero":
		if hasStringType(pass, a) {
			return newUseEmptyDiagnostic(a.Pos(), a.End(), a)
		}
		if lenArg, ok := isBuiltinLenCall(pass, a); ok {
			return newUseEmptyDiagnostic(a.Pos(), a.End(), lenArg)
		}

	case "Empty":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok {
			return newRemoveLenDiagnostic(pass, checker.Name(), call, a, lenArg)
		}
	}

	if len(call.Args) < 2 {
		return nil
	}
	b := call.Args[1]

	switch call.Fn.NameFTrimmed {
	case "Len":
		if isZero(b) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), a)
		}

	case "Equal", "EqualValues", "Exactly":
		if isEmptyStringLit(a) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), b)
		}

		arg1, ok1 := isLenCallAndZero(pass, a, b)
		arg2, ok2 := isLenCallAndZero(pass, b, a)

		if lenArg, ok := anyVal([]bool{ok1, ok2}, arg1, arg2); ok {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "LessOrEqual":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok && isZero(b) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "GreaterOrEqual":
		if lenArg, ok := isBuiltinLenCall(pass, b); ok && isZero(a) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "Less":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok && (isOne(b) || isZero(b)) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "Greater":
		if lenArg, ok := isBuiltinLenCall(pass, b); ok && (isOne(a) || isZero(a)) {
			return newUseEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}
	}
	return nil
}

func (checker Empty) checkNotEmpty(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	newUseNotEmptyDiagnostic := func(replaceStart, replaceEnd token.Pos, replaceWith ast.Expr) *analysis.Diagnostic {
		const proposed = "NotEmpty"
		return newUseFunctionDiagnostic(checker.Name(), call, proposed,
			analysis.TextEdit{
				Pos:     replaceStart,
				End:     replaceEnd,
				NewText: analysisutil.NodeBytes(pass.Fset, replaceWith),
			})
	}

	if len(call.Args) == 0 {
		return nil
	}
	a := call.Args[0]

	switch call.Fn.NameFTrimmed {
	case "Positive":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok {
			return newUseNotEmptyDiagnostic(a.Pos(), a.End(), lenArg)
		}

	case "NotZero":
		if hasStringType(pass, a) {
			return newUseNotEmptyDiagnostic(a.Pos(), a.End(), a)
		}
		if lenArg, ok := isBuiltinLenCall(pass, a); ok {
			return newUseNotEmptyDiagnostic(a.Pos(), a.End(), lenArg)
		}

	case "NotEmpty":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok {
			return newRemoveLenDiagnostic(pass, checker.Name(), call, a, lenArg)
		}
	}

	if len(call.Args) < 2 {
		return nil
	}
	b := call.Args[1]

	switch call.Fn.NameFTrimmed {
	case "NotEqual", "NotEqualValues":
		if isEmptyStringLit(a) {
			return newUseNotEmptyDiagnostic(a.Pos(), b.End(), b)
		}

		arg1, ok1 := isLenCallAndZero(pass, a, b)
		arg2, ok2 := isLenCallAndZero(pass, b, a)

		if lenArg, ok := anyVal([]bool{ok1, ok2}, arg1, arg2); ok {
			return newUseNotEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "Less":
		if lenArg, ok := isBuiltinLenCall(pass, b); ok && isZero(a) {
			return newUseNotEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}

	case "Greater":
		if lenArg, ok := isBuiltinLenCall(pass, a); ok && isZero(b) {
			return newUseNotEmptyDiagnostic(a.Pos(), b.End(), lenArg)
		}
	}
	return nil
}
