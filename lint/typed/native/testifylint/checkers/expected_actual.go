package checkers

import (
	"go/ast"
	"go/token"
	"regexp"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

// DefaultExpectedVarPattern returns the shared pattern for names such as want and expected.
var DefaultExpectedVarPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(
		`(^(exp(ected)?|want(ed)?)([A-Z]\w*)?$)|(^(\w*[a-z])?(Exp(ected)?|Want(ed)?)$)`)
})

// ExpectedActual detects reversed assertion arguments.
type ExpectedActual struct {
	expVarPattern *regexp.Regexp
}

// NewExpectedActual creates an argument order checker with the default expected name pattern.
func NewExpectedActual() *ExpectedActual {
	return &ExpectedActual{expVarPattern: DefaultExpectedVarPattern()}
}

// Name returns the testifylint checker name "expected-actual".
func (ExpectedActual) Name() string { return "expected-actual" }

// SetExpVarPattern sets the pattern for expected value names when the pattern is non-nil.
func (checker *ExpectedActual) SetExpVarPattern(p *regexp.Regexp) *ExpectedActual {
	if p != nil {
		checker.expVarPattern = p
	}
	return checker
}

// Check suggests swapping arguments when the second looks like the expected value.
func (checker ExpectedActual) Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic {
	switch call.Fn.NameFTrimmed {
	case "Equal",
		"EqualExportedValues",
		"EqualValues",
		"Exactly",
		"InDelta",
		"InDeltaMapValues",
		"InDeltaSlice",
		"InEpsilon",
		"InEpsilonSlice",
		"IsNotType",
		"IsType",
		"JSONEq",
		"NotEqual",
		"NotEqualValues",
		"NotSame",
		"Same",
		"WithinDuration",
		"YAMLEq":
	default:
		return nil
	}

	if len(call.Args) < 2 {
		return nil
	}
	first, second := call.Args[0], call.Args[1]

	if checker.isWrongExpectedActualOrder(pass, first, second) {
		return newDiagnostic(checker.Name(), call, "need to reverse actual and expected values", analysis.SuggestedFix{
			Message: "Reverse actual and expected values",
			TextEdits: []analysis.TextEdit{
				{
					Pos:     first.Pos(),
					End:     second.End(),
					NewText: formatAsCallArgs(pass, second, first),
				},
			},
		})
	}
	return nil
}

func (checker ExpectedActual) isWrongExpectedActualOrder(pass *analysis.Pass, first, second ast.Expr) bool {
	leftIsCandidate := checker.isExpectedValueCandidate(pass, first)
	rightIsCandidate := checker.isExpectedValueCandidate(pass, second)
	return rightIsCandidate && !leftIsCandidate
}

func (checker ExpectedActual) isExpectedValueCandidate(pass *analysis.Pass, expr ast.Expr) bool {
	switch v := expr.(type) {
	case *ast.ParenExpr:
		return checker.isExpectedValueCandidate(pass, v.X)

	case *ast.StarExpr:
		return checker.isExpectedValueCandidate(pass, v.X)

	case *ast.UnaryExpr:
		if v.Op == token.AND || v.Op == token.SUB {
			return checker.isExpectedValueCandidate(pass, v.X)
		}

	case *ast.CompositeLit:
		return true

	case *ast.CallExpr:
		if lv, ok := isBuiltinLenCall(pass, expr); ok {
			return isIdentNamedAfterPattern(checker.expVarPattern, lv)
		}
		return isParenExpr(v) ||
			isCastedBasicLitOrExpectedValue(v, checker.expVarPattern) ||
			isExpectedValueFactory(pass, v, checker.expVarPattern)
	}

	return isBasicLit(expr) ||
		isUntypedConst(pass, expr) ||
		isTypedConst(pass, expr) ||
		isIdentNamedAfterPattern(checker.expVarPattern, expr) ||
		isStructVarNamedAfterPattern(checker.expVarPattern, expr) ||
		isStructFieldNamedAfterPattern(checker.expVarPattern, expr)
}

func isParenExpr(ce *ast.CallExpr) bool {
	_, ok := ce.Fun.(*ast.ParenExpr)
	return ok
}

func isCastedBasicLitOrExpectedValue(ce *ast.CallExpr, pattern *regexp.Regexp) bool {
	if len(ce.Args) != 1 {
		return false
	}

	fn, ok := ce.Fun.(*ast.Ident)
	if !ok {
		return false
	}

	switch fn.Name {
	case "complex64", "complex128":
		return true

	case "uint", "uint8", "uint16", "uint32", "uint64",
		"int", "int8", "int16", "int32", "int64",
		"float32", "float64",
		"rune", "string":
		return isBasicLit(ce.Args[0]) || isIdentNamedAfterPattern(pattern, ce.Args[0])
	}
	return false
}

func isExpectedValueFactory(pass *analysis.Pass, ce *ast.CallExpr, pattern *regexp.Regexp) bool {
	switch fn := ce.Fun.(type) {
	case *ast.Ident:
		return pattern.MatchString(fn.Name)

	case *ast.SelectorExpr:
		timeDateFn := analysisutil.ObjectOf(pass.Pkg, "time", "Date")
		if timeDateFn != nil && analysisutil.IsObj(pass.TypesInfo, fn.Sel, timeDateFn) {
			return true
		}
		return pattern.MatchString(fn.Sel.Name)
	}
	return false
}
