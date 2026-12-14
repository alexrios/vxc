package actual

import (
	"go/ast"
	"go/token"
	gotypes "go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/ginkgoinfo"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegainfo"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reverseassertion"
)

// ArgType is the arg type.
type ArgType uint64

const (
	// UnknownActualArgType is the unknown actual arg type.
	UnknownActualArgType ArgType = 1 << iota
	// ErrActualArgType is the err actual arg type.
	ErrActualArgType
	// LenFuncActualArgType is the len func actual arg type.
	LenFuncActualArgType
	// CapFuncActualArgType is the cap func actual arg type.
	CapFuncActualArgType
	// ComparisonActualArgType is the comparison actual arg type.
	ComparisonActualArgType
	// LenComparisonActualArgType is the len comparison actual arg type.
	LenComparisonActualArgType
	// CapComparisonActualArgType is the cap comparison actual arg type.
	CapComparisonActualArgType
	// NilComparisonActualArgType is the nil comparison actual arg type.
	NilComparisonActualArgType
	// BinaryComparisonActualArgType is the binary comparison actual arg type.
	BinaryComparisonActualArgType
	// FuncSigArgType is the func sig arg type.
	FuncSigArgType
	// ErrFuncActualArgType is the err func actual arg type.
	ErrFuncActualArgType
	// GomegaParamArgType is the gomega param arg type.
	GomegaParamArgType
	// TBParamArgType is the tb param arg type.
	TBParamArgType
	// MultiRetsArgType is the multi rets arg type.
	MultiRetsArgType
	// ErrorMethodArgType is the error method arg type.
	ErrorMethodArgType
	// ErrorMethodNoErrArgType is the error method no err arg type.
	ErrorMethodNoErrArgType

	// ErrorTypeArgType is the error type arg type.
	ErrorTypeArgType

	// EqualZero is the equal zero.
	EqualZero
	// GreaterThanZero is the greater than zero.
	GreaterThanZero
)

// Is reports whether .
func (a ArgType) Is(val ArgType) bool {
	return a&val != 0
}

func getActualArgPayload(actualExprClone *ast.CallExpr, pass *analysis.Pass, info *gomegahandler.GomegaBasicInfo) (ArgPayload, int) {
	origArgExpr, argExprClone, actualOffset, isGomegaExpr := getActualArg(actualExprClone, info, pass)
	if !isGomegaExpr {
		return nil, 0
	}

	var arg ArgPayload

	if value.IsExprError(pass, origArgExpr, info.HasErrorMethod) {
		arg = newErrPayload(origArgExpr, argExprClone, pass, info.HasErrorMethod)
	} else if info.HasErrorMethod {
		arg = &ErrorMethodNoErrPayload{}
	} else {
		switch expr := origArgExpr.(type) {
		case *ast.CallExpr:
			arg = newFuncCallArgPayload(expr, argExprClone.(*ast.CallExpr))

		case *ast.BinaryExpr:
			arg = parseBinaryExpr(expr, argExprClone.(*ast.BinaryExpr), pass)
		}
	}

	if arg != nil {
		return arg, actualOffset
	}

	t := pass.TypesInfo.TypeOf(origArgExpr)
	if sig, ok := t.(*gotypes.Signature); ok {
		arg = getAsyncFuncArg(sig)
		if arg != nil {
			return arg, actualOffset
		}
	}

	return newRegularArgPayload(origArgExpr, argExprClone, pass), actualOffset
}

func getActualArg(actualExprClone *ast.CallExpr, info *gomegahandler.GomegaBasicInfo, pass *analysis.Pass) (ast.Expr, ast.Expr, int, bool) {
	var (
		origArgExpr    ast.Expr
		argExprClone   ast.Expr
		origActualExpr = info.RootCall
	)

	funcOffset := gomegainfo.ActualArgOffset(info.MethodName)
	if funcOffset < 0 {
		return nil, nil, 0, false
	}

	if len(origActualExpr.Args) <= funcOffset {
		return nil, nil, 0, false
	}

	origArgExpr = origActualExpr.Args[funcOffset]
	argExprClone = actualExprClone.Args[funcOffset]

	if info.RootCallType == gomegahandler.AsyncAssertionCall {
		if ginkgoinfo.IsGinkgoContext(pass.TypesInfo.TypeOf(origArgExpr)) {
			funcOffset++
			if len(origActualExpr.Args) <= funcOffset {
				return nil, nil, 0, false
			}

			origArgExpr = origActualExpr.Args[funcOffset]
			argExprClone = actualExprClone.Args[funcOffset]
		}
	}

	return origArgExpr, argExprClone, funcOffset, true
}

// ArgPayload is the arg payload.
type ArgPayload interface {
	ArgType() ArgType
}

// RegularArgPayload is the regular arg payload.
type RegularArgPayload struct {
	value.Value
}

func newRegularArgPayload(orig, clone ast.Expr, pass *analysis.Pass) *RegularArgPayload {
	return &RegularArgPayload{
		Value: value.New(orig, clone, pass),
	}
}

// ArgType returns the arg type.
func (*RegularArgPayload) ArgType() ArgType {
	return UnknownActualArgType
}

// FuncCallArgPayload is the func call arg payload.
type FuncCallArgPayload struct {
	argType ArgType

	origFunc  *ast.CallExpr
	cloneFunc *ast.CallExpr

	origVal  ast.Expr
	cloneVal ast.Expr
}

func newFuncCallArgPayload(orig, clone *ast.CallExpr) ArgPayload {
	funcName, ok := builtinFuncName(orig)
	if !ok {
		return nil
	}

	if len(orig.Args) != 1 {
		return nil
	}

	var argType ArgType
	switch funcName {
	case "len":
		argType = LenFuncActualArgType
	case "cap":
		argType = CapFuncActualArgType
	default:
		return nil
	}

	return &FuncCallArgPayload{
		argType:   argType,
		origFunc:  orig,
		cloneFunc: clone,
		origVal:   orig.Args[0],
		cloneVal:  clone.Args[0],
	}
}

// ArgType returns the arg type.
func (f *FuncCallArgPayload) ArgType() ArgType {
	return f.argType
}

// ErrPayload is the err payload.
type ErrPayload struct {
	value.Valuer
}

func newErrPayload(orig, clone ast.Expr, pass *analysis.Pass, withErrorMethod bool) ArgPayload {
	v := value.GetValuerWithError(orig, clone, pass, withErrorMethod)

	if withErrorMethod {
		return &ErrorMethodPayload{
			Valuer: v,
		}
	}

	return &ErrPayload{
		Valuer: v,
	}
}

// ArgType returns the arg type.
func (*ErrPayload) ArgType() ArgType {
	return ErrActualArgType | ErrorTypeArgType
}

// ErrorMethodNoErrPayload is the error method no err payload.
type ErrorMethodNoErrPayload struct{}

// ArgType returns the arg type.
func (ErrorMethodNoErrPayload) ArgType() ArgType {
	return ErrorMethodNoErrArgType
}

// ErrorMethodPayload is the error method payload.
type ErrorMethodPayload struct {
	value.Valuer
}

// ArgType returns the arg type.
func (ErrorMethodPayload) ArgType() ArgType {
	return ErrorMethodArgType | ErrActualArgType | ErrorTypeArgType
}

func parseBinaryExpr(origActualExpr, argExprClone *ast.BinaryExpr, pass *analysis.Pass) ArgPayload {
	left, right, op := origActualExpr.X, origActualExpr.Y, origActualExpr.Op
	replace := false
	switch realFirst := left.(type) {
	case *ast.Ident:
		info, ok := pass.TypesInfo.Types[realFirst]
		if ok {
			if value.Is[*gotypes.Basic](info.Type) && (info.Value != nil || info.IsNil()) {
				replace = true
			}
		}

	case *ast.BasicLit:
		replace = true
	}

	if replace {
		left, right = right, left
	}

	switch op {
	case token.EQL:
	case token.NEQ:
	case token.GTR, token.GEQ, token.LSS, token.LEQ:
		if replace {
			op = reverseassertion.ChangeCompareOperator(op)
		}
	default:
		return nil
	}

	leftClone, rightClone := argExprClone.X, argExprClone.Y
	if replace {
		leftClone, rightClone = rightClone, leftClone
	}

	leftVal := value.GetValuer(left, leftClone, pass)
	rightVal := value.GetValuer(right, rightClone, pass)

	if value.IsNil(right, pass) {
		return newNilComparisonPayload(leftVal, rightVal, op)
	}

	leftVal.IsFunc()
	if firstFunc, ok := left.(*ast.CallExpr); ok {
		if payload, ok := newFuncComparisonPayload(firstFunc, leftClone.(*ast.CallExpr), right, rightClone, op, pass); ok {
			return payload
		}
	}

	return newComparisonArgPayload(leftVal, rightVal, op)
}
