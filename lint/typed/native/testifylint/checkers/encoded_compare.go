package checkers

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// EncodedCompare detects direct equality checks on JSON and YAML data.
type EncodedCompare struct{}

// NewEncodedCompare creates the "encoded-compare" checker.
func NewEncodedCompare() EncodedCompare { return EncodedCompare{} }

// Name returns the testifylint checker name "encoded-compare".
func (EncodedCompare) Name() string { return "encoded-compare" }

// Check suggests JSONEq or YAMLEq when either operand looks like encoded data.
func (checker EncodedCompare) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	switch call.Fn.NameFTrimmed {
	case "Equal", "EqualValues", "Exactly":
	default:
		return nil
	}

	if len(call.Args) < 2 {
		return nil
	}
	lhs, rhs := call.Args[0], call.Args[1]

	a, aIsExplicitJSON := checker.unwrap(pass, call.Args[0])
	b, bIsExplicitJSON := checker.unwrap(pass, call.Args[1])

	var proposed string
	switch {
	case aIsExplicitJSON, bIsExplicitJSON, isJSONStyleExpr(pass, a), isJSONStyleExpr(pass, b):
		proposed = "JSONEq"
	case isYAMLStyleExpr(pass, a), isYAMLStyleExpr(pass, b):
		proposed = "YAMLEq"
	}

	if proposed != "" {
		return newUseFunctionDiagnostic(checker.Name(), call, proposed,
			analysis.TextEdit{
				Pos:     lhs.Pos(),
				End:     lhs.End(),
				NewText: formatWithStringCastForBytes(pass, a),
			},
			analysis.TextEdit{
				Pos:     rhs.Pos(),
				End:     rhs.End(),
				NewText: formatWithStringCastForBytes(pass, b),
			},
		)
	}
	return nil
}

func (checker EncodedCompare) unwrap(pass *analysis.Pass, e ast.Expr) (ast.Expr, bool) {
	ce, ok := e.(*ast.CallExpr)
	if !ok {
		return e, false
	}
	if len(ce.Args) == 0 {
		return e, false
	}

	if isJSONRawMessageCast(pass, ce) {
		if isNil(ce.Args[0]) {
			return checker.unwrap(pass, ce.Args[0])
		}

		v, _ := checker.unwrap(pass, ce.Args[0])
		return v, true
	}

	if isIdentWithName("string", ce.Fun) ||
		isByteArray(ce.Fun) ||
		isStringsReplaceCall(pass, ce) ||
		isStringsReplaceAllCall(pass, ce) ||
		isStringsTrimCall(pass, ce) ||
		isStringsTrimSpaceCall(pass, ce) {
		return checker.unwrap(pass, ce.Args[0])
	}
	return e, false
}
