// Package goprintffuncname is the goprintffuncname analyzer of github.com/golangci/go-printf-func-name v0.1.1, owned by
// vxc: it reports printf-like functions whose name does not end in f.
package goprintffuncname

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports the printf-like functions, a string format parameter followed by ...any, that are not named with an f suffix.
var Analyzer = &analysis.Analyzer{
	Name:     "goprintffuncname",
	Doc:      "Checks that printf-like functions are named with `f` at the end.",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(node ast.Node) {
		funcDecl := node.(*ast.FuncDecl)
		if res := funcDecl.Type.Results; res != nil && len(res.List) != 0 {
			return
		}
		params := funcDecl.Type.Params.List
		if len(params) < 2 {
			return
		}
		formatParamType, ok := params[len(params)-2].Type.(*ast.Ident)
		if !ok {
			return
		}
		if formatParamType.Name != "string" {
			return
		}
		formatParamNames := params[len(params)-2].Names
		if len(formatParamNames) == 0 || formatParamNames[len(formatParamNames)-1].Name != "format" {
			return
		}
		argsParamType, ok := params[len(params)-1].Type.(*ast.Ellipsis)
		if !ok {
			return
		}
		if !isAny(argsParamType) {
			return
		}
		if strings.HasSuffix(funcDecl.Name.Name, "f") {
			return
		}
		pass.Reportf(node.Pos(), "printf-like formatting function '%s' should be named '%sf'",
			funcDecl.Name.Name, funcDecl.Name.Name)
	})
	return nil, nil
}

func isAny(ell *ast.Ellipsis) bool {
	switch elt := ell.Elt.(type) {
	case *ast.InterfaceType:
		if elt.Methods != nil && len(elt.Methods.List) != 0 {
			return false
		}
		return true
	case *ast.Ident:
		if elt.Name == "any" {
			return true
		}
	}
	return false
}
