package matcher

import (
	"go/ast"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/typecheck"
)

// HaveOccurredMatcher is the have occurred matcher of a gomega matcher.
type HaveOccurredMatcher struct{}

// Type is the kind of an expression.
func (m *HaveOccurredMatcher) Type() Type {
	return HaveOccurredMatcherType
}

// MatcherName returns the matcher name.
func (m *HaveOccurredMatcher) MatcherName() string {
	return haveOccurred
}

// SucceedMatcher is the succeed matcher of a gomega matcher.
type SucceedMatcher struct{}

// Type is the kind of an expression.
func (m *SucceedMatcher) Type() Type {
	return SucceedMatcherType
}

// MatcherName returns the matcher name.
func (m *SucceedMatcher) MatcherName() string {
	return succeed
}

// MatchErrorMatcher is the match error matcher of a gomega matcher.
type MatchErrorMatcher interface {
	Info
	AllowedNumArgs() int
	NumArgs() int
}

// InvalidMatchErrorMatcher is the invalid match error matcher of a gomega matcher.
type InvalidMatchErrorMatcher struct {
	firstAgr ast.Expr
	numArgs  int
}

// Type is the kind of an expression.
func (m *InvalidMatchErrorMatcher) Type() Type {
	return MatchErrorMatcherType
}

// MatcherName returns the matcher name.
func (m *InvalidMatchErrorMatcher) MatcherName() string {
	return matchError
}

// AllowedNumArgs returns the allowed num args.
func (m *InvalidMatchErrorMatcher) AllowedNumArgs() int {
	return 1
}

// NumArgs returns the num args.
func (m *InvalidMatchErrorMatcher) NumArgs() int {
	return m.numArgs
}

// GetValueExpr returns the value expr.
func (m *InvalidMatchErrorMatcher) GetValueExpr() ast.Expr {
	return m.firstAgr
}

// MatchErrorMatcherWithErr is the match error matcher with err.
type MatchErrorMatcherWithErr struct {
	numArgs int
}

// Type is the kind of an expression.
func (m *MatchErrorMatcherWithErr) Type() Type {
	return MatchErrorMatcherType | ErrMatchWithErr
}

// MatcherName returns the matcher name.
func (m *MatchErrorMatcherWithErr) MatcherName() string {
	return matchError
}

// AllowedNumArgs returns the allowed num args.
func (m *MatchErrorMatcherWithErr) AllowedNumArgs() int {
	return 1
}

// NumArgs returns the num args.
func (m *MatchErrorMatcherWithErr) NumArgs() int {
	return m.numArgs
}

// MatchErrorMatcherWithErrFunc is the match error matcher with err func.
type MatchErrorMatcherWithErrFunc struct {
	numArgs           int
	secondArgIsString bool
}

// Type is the kind of an expression.
func (m *MatchErrorMatcherWithErrFunc) Type() Type {
	return MatchErrorMatcherType | ErrMatchWithErrFunc
}

// MatcherName returns the matcher name.
func (m *MatchErrorMatcherWithErrFunc) MatcherName() string {
	return matchError
}

// AllowedNumArgs returns the allowed num args.
func (m *MatchErrorMatcherWithErrFunc) AllowedNumArgs() int {
	return 2
}

// NumArgs returns the num args.
func (m *MatchErrorMatcherWithErrFunc) NumArgs() int {
	return m.numArgs
}

// IsSecondArgString reports whether second arg string.
func (m *MatchErrorMatcherWithErrFunc) IsSecondArgString() bool {
	return m.secondArgIsString
}

// MatchErrorMatcherWithString is the match error matcher with string.
type MatchErrorMatcherWithString struct {
	numArgs int
}

// Type is the kind of an expression.
func (m *MatchErrorMatcherWithString) Type() Type {
	return MatchErrorMatcherType | ErrMatchWithString
}

// MatcherName returns the matcher name.
func (m *MatchErrorMatcherWithString) MatcherName() string {
	return matchError
}

// AllowedNumArgs returns the allowed num args.
func (m *MatchErrorMatcherWithString) AllowedNumArgs() int {
	return 1
}

// NumArgs returns the num args.
func (m *MatchErrorMatcherWithString) NumArgs() int {
	return m.numArgs
}

// MatchErrorMatcherWithMatcher is the match error matcher with matcher of a gomega matcher.
type MatchErrorMatcherWithMatcher struct {
	numArgs int
}

// Type is the kind of an expression.
func (m *MatchErrorMatcherWithMatcher) Type() Type {
	return MatchErrorMatcherType | ErrMatchWithMatcher
}

// MatcherName returns the matcher name.
func (m *MatchErrorMatcherWithMatcher) MatcherName() string {
	return matchError
}

// AllowedNumArgs returns the allowed num args.
func (m *MatchErrorMatcherWithMatcher) AllowedNumArgs() int {
	return 1
}

// NumArgs returns the num args.
func (m *MatchErrorMatcherWithMatcher) NumArgs() int {
	return m.numArgs
}

func newMatchErrorMatcher(args []ast.Expr, pass *analysis.Pass) MatchErrorMatcher {
	numArgs := len(args)
	if value.IsExprError(pass, args[0], false) {
		return &MatchErrorMatcherWithErr{numArgs: numArgs}
	}

	t := pass.TypesInfo.TypeOf(args[0])
	if isString(args[0], pass) {
		return &MatchErrorMatcherWithString{numArgs: numArgs}
	}

	if typecheck.ImplementsGomegaMatcher(t) {
		return &MatchErrorMatcherWithMatcher{numArgs: numArgs}
	}

	if isFuncErrBool(t) {
		isString := false
		if numArgs > 1 {
			t2 := pass.TypesInfo.TypeOf(args[1])
			isString = gotypes.Identical(t2, gotypes.Typ[gotypes.String])
		}
		return &MatchErrorMatcherWithErrFunc{numArgs: numArgs, secondArgIsString: isString}
	}

	return &InvalidMatchErrorMatcher{numArgs: numArgs}
}

func isString(exp ast.Expr, pass *analysis.Pass) bool {
	t := pass.TypesInfo.TypeOf(exp)
	return gotypes.Identical(t, gotypes.Typ[gotypes.String])
}

func isFuncErrBool(t gotypes.Type) bool {
	sig, ok := t.(*gotypes.Signature)
	if !ok {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}

	if !typecheck.ImplementsError(sig.Params().At(0).Type()) {
		return false
	}

	b, ok := sig.Results().At(0).Type().(*gotypes.Basic)
	if ok && b.Name() == "bool" && b.Info() == gotypes.IsBoolean && b.Kind() == gotypes.Bool {
		return true
	}

	return false
}
