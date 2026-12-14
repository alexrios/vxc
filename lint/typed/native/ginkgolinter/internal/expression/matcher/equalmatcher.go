package matcher

import (
	"go/ast"
	"go/constant"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
)

func newEqualMatcher(orig, clone ast.Expr, pass *analysis.Pass) Info {
	t := pass.TypesInfo.Types[orig]

	if t.Value != nil {
		if t.Value.Kind() == constant.Bool {
			if t.Value.String() == "true" {
				return &EqualTrueMatcher{}
			}
			return &EqualFalseMatcher{}
		}
	}

	if value.IsNil(orig, pass) {
		return &EqualNilMatcher{
			gotype: pass.TypesInfo.TypeOf(orig),
		}
	}

	val := value.GetValuer(orig, clone, pass)

	return &EqualMatcher{
		val: val,
	}
}

// EqualMatcher is the equal matcher of a gomega matcher.
type EqualMatcher struct {
	val value.Valuer
}

// Type is the kind of an expression.
func (EqualMatcher) Type() Type {
	return EqualMatcherType
}

// MatcherName returns the matcher name.
func (EqualMatcher) MatcherName() string {
	return equal
}

// GetValue returns the value.
func (m EqualMatcher) GetValue() constant.Value {
	return m.val.GetValue()
}

// GetType returns the type.
func (m EqualMatcher) GetType() gotypes.Type {
	return m.val.GetType()
}

// GetValueExpr returns the value expr.
func (m EqualMatcher) GetValueExpr() ast.Expr {
	return m.val.GetValueExpr()
}

// IsValueZero reports whether value zero.
func (m EqualMatcher) IsValueZero() bool {
	return m.val.IsValueZero()
}

// IsValueInt reports whether value int.
func (m EqualMatcher) IsValueInt() bool {
	return m.val.IsValueInt()
}

// IsValueNumeric reports whether value numeric.
func (m EqualMatcher) IsValueNumeric() bool {
	return m.val.IsValueNumeric()
}

// IsError reports whether error.
func (m EqualMatcher) IsError() bool {
	return m.val.IsError()
}

// IsFunc reports whether func.
func (m EqualMatcher) IsFunc() bool {
	return m.val.IsFunc()
}

// IsInterface reports whether interface.
func (m EqualMatcher) IsInterface() bool {
	return m.val.IsInterface()
}

// IsPointer reports whether pointer.
func (m EqualMatcher) IsPointer() bool {
	return m.val.IsPointer()
}

// EqualNilMatcher is the equal nil matcher of a gomega matcher.
type EqualNilMatcher struct {
	gotype gotypes.Type
}

// Type is the kind of an expression.
func (EqualNilMatcher) Type() Type {
	return EqualNilMatcherType | EqualMatcherType | EqualValueMatcherType
}

// MatcherName returns the matcher name.
func (EqualNilMatcher) MatcherName() string {
	return equal
}

// GetType returns the type.
func (n EqualNilMatcher) GetType() gotypes.Type {
	return n.gotype
}

// EqualTrueMatcher is the equal true matcher of a gomega matcher.
type EqualTrueMatcher struct{}

// Type is the kind of an expression.
func (EqualTrueMatcher) Type() Type {
	return EqualMatcherType | EqualBoolValueMatcherType | BoolValueTrue
}

// MatcherName returns the matcher name.
func (EqualTrueMatcher) MatcherName() string {
	return equal
}

// EqualFalseMatcher is the equal false matcher of a gomega matcher.
type EqualFalseMatcher struct{}

// Type is the kind of an expression.
func (EqualFalseMatcher) Type() Type {
	return EqualMatcherType | EqualBoolValueMatcherType | BoolValueFalse
}

// MatcherName returns the matcher name.
func (EqualFalseMatcher) MatcherName() string {
	return equal
}
