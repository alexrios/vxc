package checkers

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/testify"
)

// CallMeta records an assertion call and its arguments with and without the test handle.
type CallMeta struct {
	Call *ast.CallExpr

	analysis.Range

	IsPkg bool

	IsAssert bool

	Selector *ast.SelectorExpr

	SelectorXStr string

	Fn FnMeta

	Args []ast.Expr

	ArgsRaw []ast.Expr
}

// String returns the assertion's selector without the call arguments.
func (c CallMeta) String() string {
	return c.SelectorXStr + "." + c.Fn.Name
}

// FnMeta records an assertion's name, formatting suffix, signature and source range.
type FnMeta struct {
	analysis.Range

	Name string

	NameFTrimmed string

	IsFmt bool

	Signature *types.Signature
}

// NewCallMeta describes a resolved assert or require call and returns nil for other calls.
func NewCallMeta(pass *analysis.Pass, ce *ast.CallExpr) *CallMeta {
	se, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok || se.Sel == nil {
		return nil
	}
	fnName := se.Sel.Name

	initiatorPkg, isPkgCall := func() (*types.Package, bool) {

		if sel, isSel := pass.TypesInfo.Selections[se]; isSel {
			return sel.Obj().Pkg(), false
		}

		if id, isIdent := se.X.(*ast.Ident); isIdent {
			if selObj := pass.TypesInfo.ObjectOf(id); selObj != nil {
				if pkg, isPkgName := selObj.(*types.PkgName); isPkgName {
					return pkg.Imported(), true
				}
			}
		}
		return nil, false
	}()
	if initiatorPkg == nil {
		return nil
	}

	isAssert := analysisutil.IsPkg(initiatorPkg, testify.AssertPkgName, testify.AssertPkgPath)
	isRequire := analysisutil.IsPkg(initiatorPkg, testify.RequirePkgName, testify.RequirePkgPath)
	if !isAssert && !isRequire {
		return nil
	}

	funcObj, ok := typeutil.Callee(pass.TypesInfo, ce).(*types.Func)
	if !ok {
		return nil
	}

	return &CallMeta{
		Call:         ce,
		Range:        ce,
		IsPkg:        isPkgCall,
		IsAssert:     isAssert,
		Selector:     se,
		SelectorXStr: analysisutil.NodeString(pass.Fset, se.X),
		Fn: FnMeta{
			Range:        se.Sel,
			Name:         fnName,
			NameFTrimmed: strings.TrimSuffix(fnName, "f"),
			IsFmt:        strings.HasSuffix(fnName, "f"),
			Signature:    funcObj.Type().(*types.Signature),
		},
		Args:    trimTArg(pass, ce.Args),
		ArgsRaw: ce.Args,
	}
}

func trimTArg(pass *analysis.Pass, args []ast.Expr) []ast.Expr {
	if len(args) == 0 {
		return args
	}

	if implementsTestingT(pass, args[0]) {
		return args[1:]
	}
	return args
}
