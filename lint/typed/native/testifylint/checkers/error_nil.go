package checkers

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// ErrorNil prefers error assertions for checks against nil.
type ErrorNil struct{}

// NewErrorNil creates the "error-nil" checker.
func NewErrorNil() ErrorNil { return ErrorNil{} }

// Name returns the testifylint checker name "error-nil".
func (ErrorNil) Name() string { return "error-nil" }

// Check suggests NoError or Error for equivalent checks on error values.
func (checker ErrorNil) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	const (
		errorFn   = "Error"
		noErrorFn = "NoError"
	)

	proposedFn, survivingArg, replacementEndPos := func() (string, ast.Expr, token.Pos) {
		switch call.Fn.NameFTrimmed {
		case "Nil", "Empty", "Zero":
			if len(call.Args) >= 1 && isError(pass, call.Args[0]) {
				return noErrorFn, call.Args[0], call.Args[0].End()
			}

		case "NotNil", "NotEmpty", "NotZero":
			if len(call.Args) >= 1 && isError(pass, call.Args[0]) {
				return errorFn, call.Args[0], call.Args[0].End()
			}

		case "Equal", "EqualValues", "Exactly", "ErrorIs", "IsType":
			if len(call.Args) < 2 {
				return "", nil, token.NoPos
			}
			a, b := call.Args[0], call.Args[1]

			switch {
			case isError(pass, a) && isNil(b):
				return noErrorFn, a, b.End()
			case isNil(a) && isError(pass, b):
				return noErrorFn, b, b.End()
			}

		case "NotEqual", "NotEqualValues", "NotErrorIs", "IsNotType":
			if len(call.Args) < 2 {
				return "", nil, token.NoPos
			}
			a, b := call.Args[0], call.Args[1]

			switch {
			case isError(pass, a) && isNil(b):
				return errorFn, a, b.End()
			case isNil(a) && isError(pass, b):
				return errorFn, b, b.End()
			}
		}
		return "", nil, token.NoPos
	}()

	if proposedFn != "" {
		return newUseFunctionDiagnostic(checker.Name(), call, proposedFn,
			analysis.TextEdit{
				Pos:     call.Args[0].Pos(),
				End:     replacementEndPos,
				NewText: analysisutil.NodeBytes(pass.Fset, survivingArg),
			})
	}
	return nil
}
