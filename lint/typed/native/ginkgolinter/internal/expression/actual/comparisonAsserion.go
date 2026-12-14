package actual

import (
	"go/ast"
	"go/constant"
	"go/token"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
)

// ComparisonActualPayload is the comparison actual payload.
type ComparisonActualPayload interface {
	GetOp() token.Token
	GetLeft() value.Valuer
	GetRight() value.Valuer
}

// FuncComparisonPayload is the func comparison payload.
type FuncComparisonPayload struct {
	op      token.Token
	argType ArgType
	val     value.Valuer
	left    value.Valuer
	arg     ast.Expr
}

func newFuncComparisonPayload(origLeft, leftClone *ast.CallExpr, origRight, rightClone ast.Expr, op token.Token, pass *analysis.Pass) (*FuncComparisonPayload, bool) {
	funcName, ok := builtinFuncName(origLeft)
	if !ok {
		return nil, false
	}

	if len(origLeft.Args) != 1 {
		return nil, false
	}

	left := value.GetValuer(origLeft, leftClone, pass)
	val := value.GetValuer(origRight, rightClone, pass)

	argType := ComparisonActualArgType
	switch funcName {
	case "len":
		argType |= LenComparisonActualArgType

		if val.IsValueNumeric() {
			if val.IsValueZero() {
				switch op {
				case token.EQL:
					argType |= EqualZero

				case token.NEQ, token.GTR:
					argType |= GreaterThanZero
				}
			} else if val.GetValue().String() == "1" && op == token.GEQ {
				argType |= GreaterThanZero
			}
		}

		if !argType.Is(GreaterThanZero) && op != token.EQL && op != token.NEQ {
			return nil, false
		}

	case "cap":
		if op != token.EQL && op != token.NEQ {
			return nil, false
		}
		argType |= CapComparisonActualArgType

	default:
		return nil, false
	}

	return &FuncComparisonPayload{
		op:      op,
		argType: argType,
		val:     val,
		left:    left,
		arg:     leftClone.Args[0],
	}, true
}

// GetLeft returns the left.
func (f *FuncComparisonPayload) GetLeft() value.Valuer {
	return f.left
}

// GetRight returns the right.
func (f *FuncComparisonPayload) GetRight() value.Valuer {
	return f.val
}

// ArgType returns the arg type.
func (f *FuncComparisonPayload) ArgType() ArgType {
	return f.argType
}

// GetOp returns the op.
func (f *FuncComparisonPayload) GetOp() token.Token {
	return f.op
}

// GetValue returns the value.
func (f *FuncComparisonPayload) GetValue() constant.Value {
	return f.val.GetValue()
}

// GetType returns the type.
func (f *FuncComparisonPayload) GetType() gotypes.Type {
	return f.val.GetType()
}

// GetValueExpr returns the value expr.
func (f *FuncComparisonPayload) GetValueExpr() ast.Expr {
	return f.val.GetValueExpr()
}

// IsError reports whether error.
func (f *FuncComparisonPayload) IsError() bool {
	return f.val.IsError()
}

// IsValueZero reports whether value zero.
func (f *FuncComparisonPayload) IsValueZero() bool {
	return f.val.IsValueZero()
}

// IsFunc reports whether func.
func (f *FuncComparisonPayload) IsFunc() bool {
	return true
}

// IsValueNumeric reports whether value numeric.
func (f *FuncComparisonPayload) IsValueNumeric() bool {
	return f.val.IsValueNumeric()
}

// IsValueInt reports whether value int.
func (f *FuncComparisonPayload) IsValueInt() bool {
	return f.val.IsValueInt()
}

// IsInterface reports whether interface.
func (f *FuncComparisonPayload) IsInterface() bool {
	return f.val.IsInterface()
}

// IsPointer reports whether pointer.
func (f *FuncComparisonPayload) IsPointer() bool {
	return f.val.IsPointer()
}

// GetFuncArg returns the func arg.
func (f *FuncComparisonPayload) GetFuncArg() ast.Expr {
	return f.arg
}

// ComparisonArgPayload is the comparison arg payload.
type ComparisonArgPayload struct {
	left  value.Valuer
	right value.Valuer
	op    token.Token
}

func newComparisonArgPayload(left, right value.Valuer, op token.Token) *ComparisonArgPayload {
	return &ComparisonArgPayload{
		left:  left,
		right: right,
		op:    op,
	}
}

// ArgType returns the arg type.
func (*ComparisonArgPayload) ArgType() ArgType {
	return BinaryComparisonActualArgType | ComparisonActualArgType
}

// GetOp returns the op.
func (c *ComparisonArgPayload) GetOp() token.Token {
	return c.op
}

// GetLeft returns the left.
func (c *ComparisonArgPayload) GetLeft() value.Valuer {
	return c.left
}

// GetRight returns the right.
func (c *ComparisonArgPayload) GetRight() value.Valuer {
	return c.right
}

// NilComparisonPayload is the nil comparison payload.
type NilComparisonPayload struct {
	val   value.Valuer
	right value.Valuer
	op    token.Token
}

func newNilComparisonPayload(val, right value.Valuer, op token.Token) *NilComparisonPayload {
	return &NilComparisonPayload{
		val:   val,
		right: right,
		op:    op,
	}
}

// ArgType returns the arg type.
func (*NilComparisonPayload) ArgType() ArgType {
	return NilComparisonActualArgType
}

// GetLeft returns the left.
func (n *NilComparisonPayload) GetLeft() value.Valuer {
	return n.val
}

// GetRight returns the right.
func (n *NilComparisonPayload) GetRight() value.Valuer {
	return n.right
}

// GetType returns the type.
func (n *NilComparisonPayload) GetType() gotypes.Type {
	return n.val.GetType()
}

// GetValue returns the value.
func (n *NilComparisonPayload) GetValue() constant.Value {
	return n.val.GetValue()
}

// GetValueExpr returns the value expr.
func (n *NilComparisonPayload) GetValueExpr() ast.Expr {
	return n.val.GetValueExpr()
}

// IsValueInt reports whether value int.
func (n *NilComparisonPayload) IsValueInt() bool {
	return n.val.IsValueInt()
}

// IsError reports whether error.
func (n *NilComparisonPayload) IsError() bool {
	return n.val.IsError()
}

// IsValueNumeric reports whether value numeric.
func (n *NilComparisonPayload) IsValueNumeric() bool {
	return n.val.IsValueNumeric()
}

// IsFunc reports whether func.
func (n *NilComparisonPayload) IsFunc() bool {
	return n.val.IsFunc()
}

// IsValueZero reports whether value zero.
func (n *NilComparisonPayload) IsValueZero() bool {
	return n.val.IsValueZero()
}

// IsInterface reports whether interface.
func (n *NilComparisonPayload) IsInterface() bool {
	return n.val.IsInterface()
}

// IsPointer reports whether pointer.
func (n *NilComparisonPayload) IsPointer() bool {
	return n.val.IsPointer()
}

// GetOp returns the op.
func (n *NilComparisonPayload) GetOp() token.Token {
	return n.op
}

func builtinFuncName(callExpr *ast.CallExpr) (string, bool) {
	argFunc, ok := callExpr.Fun.(*ast.Ident)
	if !ok {
		return "", false
	}

	if len(callExpr.Args) != 1 {
		return "", false
	}

	switch name := argFunc.Name; name {
	case "len", "cap", "min", "max":
		return name, true
	default:
		return "", false
	}
}
