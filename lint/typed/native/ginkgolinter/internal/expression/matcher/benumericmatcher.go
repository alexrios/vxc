package matcher

import (
	"go/ast"
	"go/constant"
	"go/token"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
)

// BeNumericallyMatcher is the be numerically matcher of a gomega matcher.
type BeNumericallyMatcher struct {
	op      token.Token
	value   value.Valuer
	argType Type
}

var compareOps = map[string]token.Token{
	`"=="`: token.EQL,
	`"<"`:  token.LSS,
	`">"`:  token.GTR,
	`"="`:  token.ASSIGN,
	`"!="`: token.NEQ,
	`"<="`: token.LEQ,
	`">="`: token.GEQ,
}

func getCompareOp(opExp ast.Expr) token.Token {
	basic, ok := opExp.(*ast.BasicLit)
	if !ok {
		return token.ILLEGAL
	}
	if basic.Kind != token.STRING {
		return token.ILLEGAL
	}

	if tk, ok := compareOps[basic.Value]; ok {
		return tk
	}

	return token.ILLEGAL
}

func newBeNumericallyMatcher(opExp, orig, clone ast.Expr, pass *analysis.Pass) Info {
	op := getCompareOp(opExp)
	if op == token.ILLEGAL {
		return &UnspecifiedMatcher{
			matcherName: beNumerically,
		}
	}

	val := value.GetValuer(orig, clone, pass)
	argType := BeNumericallyMatcherType

	if val.IsValueNumeric() {
		if v := val.GetValue().String(); v == "0" {
			switch op {
			case token.EQL:
				argType |= EqualZero

			case token.NEQ, token.GTR:
				argType |= GreaterThanZero
			}
		} else if v == "1" && op == token.GEQ {
			argType |= GreaterThanZero
		}
	}

	return &BeNumericallyMatcher{
		op:      op,
		value:   val,
		argType: argType,
	}
}

// Type is the kind of an expression.
func (m BeNumericallyMatcher) Type() Type {
	return m.argType
}

// MatcherName returns the matcher name.
func (BeNumericallyMatcher) MatcherName() string {
	return beNumerically
}

// GetValueExpr returns the value expr.
func (m BeNumericallyMatcher) GetValueExpr() ast.Expr {
	return m.value.GetValueExpr()
}

// GetValue returns the value.
func (m BeNumericallyMatcher) GetValue() constant.Value {
	return m.value.GetValue()
}

// GetType returns the type.
func (m BeNumericallyMatcher) GetType() gotypes.Type {
	return m.value.GetType()
}

// GetOp returns the op.
func (m BeNumericallyMatcher) GetOp() token.Token {
	return m.op
}

// IsValueZero reports whether value zero.
func (m BeNumericallyMatcher) IsValueZero() bool {
	return m.value.IsValueZero()
}

// IsValueInt reports whether value int.
func (m BeNumericallyMatcher) IsValueInt() bool {
	return m.value.IsValueInt()
}

// IsValueNumeric reports whether value numeric.
func (m BeNumericallyMatcher) IsValueNumeric() bool {
	return m.value.IsValueNumeric()
}

// IsError reports whether error.
func (m BeNumericallyMatcher) IsError() bool {
	return m.value.IsError()
}

// IsFunc reports whether func.
func (m BeNumericallyMatcher) IsFunc() bool {
	return m.value.IsFunc()
}

// IsInterface reports whether interface.
func (m BeNumericallyMatcher) IsInterface() bool {
	return m.value.IsInterface()
}

// IsPointer reports whether pointer.
func (m BeNumericallyMatcher) IsPointer() bool {
	return m.value.IsPointer()
}
