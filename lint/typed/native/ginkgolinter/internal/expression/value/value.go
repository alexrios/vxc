// Package value is part of the ginkgolinter translation.
package value

import (
	"go/ast"
	"go/constant"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/typecheck"
)

// Valuer yields a value of an expression.
type Valuer interface {
	GetValue() constant.Value
	GetType() gotypes.Type
	GetValueExpr() ast.Expr
	IsValueZero() bool
	IsValueInt() bool
	IsValueNumeric() bool
	IsError() bool
	IsFunc() bool
	IsInterface() bool
	IsPointer() bool
}

// GetValuer returns the valuer.
func GetValuer(orig, clone ast.Expr, pass *analysis.Pass) Valuer {
	return GetValuerWithError(orig, clone, pass, false)
}

// GetValuerWithError returns the valuer with error.
func GetValuerWithError(orig, clone ast.Expr, pass *analysis.Pass, withErrorMethod bool) Valuer {
	val := New(orig, clone, pass)
	unspecified := UnspecifiedValue{
		Value: val,
	}

	if orig == nil {
		return unspecified
	}

	if IsExprError(pass, orig, withErrorMethod) {
		return &ErrValue{
			Value: val,
			err:   clone,
		}
	}

	if val.GetValue() == nil || !val.tv.IsValue() {
		return unspecified
	}

	if val.GetValue().Kind() == constant.Int {
		num, ok := constant.Int64Val(val.GetValue())
		if !ok {
			return unspecified
		}
		return &IntValue{
			Value: val,
			val:   num,
		}
	}

	return unspecified
}

// Value is the value.
type Value struct {
	expr ast.Expr
	tv   gotypes.TypeAndValue
}

// New returns a new .
func New(orig, clone ast.Expr, pass *analysis.Pass) Value {
	tv := pass.TypesInfo.Types[orig]

	return Value{
		expr: clone,
		tv:   tv,
	}
}

// GetValueExpr returns the value expr.
func (v Value) GetValueExpr() ast.Expr {
	return v.expr
}

// GetValue returns the value.
func (v Value) GetValue() constant.Value {
	return v.tv.Value
}

// GetType returns the type.
func (v Value) GetType() gotypes.Type {
	return v.tv.Type
}

// IsInterface reports whether interface.
func (v Value) IsInterface() bool {
	return gotypes.IsInterface(v.tv.Type)
}

// IsPointer reports whether pointer.
func (v Value) IsPointer() bool {
	return Is[*gotypes.Pointer](v.tv.Type)
}

// IsNil reports whether nil.
func (v Value) IsNil() bool {
	return v.tv.IsNil()
}

// UnspecifiedValue is the unspecified value.
type UnspecifiedValue struct {
	Value
}

// IsValueZero reports whether value zero.
func (u UnspecifiedValue) IsValueZero() bool {
	return false
}

// IsValueInt reports whether value int.
func (u UnspecifiedValue) IsValueInt() bool {
	return false
}

// IsValueNumeric reports whether value numeric.
func (u UnspecifiedValue) IsValueNumeric() bool {
	return false
}

// IsError reports whether error.
func (u UnspecifiedValue) IsError() bool {
	return false
}

// IsFunc reports whether func.
func (u UnspecifiedValue) IsFunc() bool {
	return isFunc(u.GetValueExpr())
}

// ErrValue is the err value.
type ErrValue struct {
	Value
	err ast.Expr
}

// IsValueZero reports whether value zero.
func (e ErrValue) IsValueZero() bool {
	return false
}

// IsValueInt reports whether value int.
func (e ErrValue) IsValueInt() bool {
	return false
}

// IsValueNumeric reports whether value numeric.
func (e ErrValue) IsValueNumeric() bool {
	return false
}

// IsError reports whether error.
func (e ErrValue) IsError() bool {
	return true
}

// IsFunc reports whether func.
func (e ErrValue) IsFunc() bool {
	return isFunc(e.GetValueExpr())
}

// IntValuer is the int valuer.
type IntValuer interface {
	GetIntValue() int64
}

// IntValue is the int value.
type IntValue struct {
	Value
	val int64
}

// IsValueZero reports whether value zero.
func (i IntValue) IsValueZero() bool {
	return i.val == 0
}

// IsValueInt reports whether value int.
func (i IntValue) IsValueInt() bool {
	return i.val == 0
}

// IsValueNumeric reports whether value numeric.
func (i IntValue) IsValueNumeric() bool {
	return true
}

// IsError reports whether error.
func (i IntValue) IsError() bool {
	return false
}

// IsFunc reports whether func.
func (i IntValue) IsFunc() bool {
	return false
}

// GetIntValue returns the int value.
func (i IntValue) GetIntValue() int64 {
	return i.val
}

func isFunc(exp ast.Expr) bool {
	return Is[*ast.CallExpr](exp)
}

// Is reports whether .
func Is[T any](x any) bool {
	_, matchType := x.(T)
	return matchType
}

// IsExprError reports whether expr error.
func IsExprError(pass *analysis.Pass, expr ast.Expr, withErrorMethod bool) bool {
	actualArgType := pass.TypesInfo.TypeOf(expr)
	switch t := actualArgType.(type) {
	case *gotypes.Named:
		return typecheck.ImplementsError(actualArgType)

	case *gotypes.Pointer:
		if typecheck.ImplementsError(t) {
			return true
		}

		if tt, ok := t.Elem().(*gotypes.Named); ok {
			return typecheck.ImplementsError(tt)
		}

	case *gotypes.Tuple:
		if t.Len() > 0 {
			retVal := t.At(0).Type()
			if withErrorMethod {
				retVal = t.At(t.Len() - 1).Type()
			}

			switch retVal.(type) {
			case *gotypes.Named, *gotypes.Pointer:
				if typecheck.ImplementsError(retVal) {
					return true
				}
			}
		}
	}
	return false
}

// IsNil reports whether nil.
func IsNil(exp ast.Expr, pass *analysis.Pass) bool {
	id, ok := exp.(*ast.Ident)
	if !ok {
		return false
	}

	return pass.TypesInfo.Types[id].IsNil()
}
