// Package unexported is the unexported analyzer of github.com/uudashr/iface v1.5.3, owned by vxc: it reports exported interfaces that are only used inside their package.
package unexported

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/iface/internal/directive"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// New returns the unexported analyzer, reporting unexported interfaces used in exported functions or methods.
func New() *analysis.Analyzer {
	r := runner{}

	analyzer := &analysis.Analyzer{
		Name:     "unexported",
		Doc:      "Detects interfaces which are not exported but are used as parameters or return values in exported functions or methods.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run:      r.run,
	}

	return analyzer
}

type runner struct {
}

func (r *runner) run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {
		funcDecl := n.(*ast.FuncDecl)

		if directive.ShouldIgnore(funcDecl.Doc, pass.Analyzer.Name) {
			return
		}

		var recvName string

		if recv := funcDecl.Recv; recv != nil {
			recvName = r.recvName(pass, recv.List[0].Type)
		}

		if !funcDecl.Name.IsExported() {

			return
		}

		for _, param := range funcDecl.Type.Params.List {
			r.checkType(pass, param.Type, funcDecl, recvName, "parameter")
		}

		if funcDecl.Type.Results == nil {

			return
		}

		for _, result := range funcDecl.Type.Results.List {
			r.checkType(pass, result.Type, funcDecl, recvName, "return value")
		}
	})

	return nil, nil
}

func findIdent(expr ast.Expr) ast.Expr {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.Ellipsis:
			expr = e.Elt
		case *ast.ArrayType:
			expr = e.Elt
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.ChanType:
			expr = e.Value
		case *ast.MapType:
			expr = e.Value
		case *ast.Ident, *ast.SelectorExpr:
			return e
		default:

			return nil
		}
	}
}

func formatType(pass *analysis.Pass, expr ast.Expr, infoType types.Type) string {
	qualifier := func(p *types.Package) string {
		if p == pass.Pkg {
			return ""
		}

		return p.Name()
	}

	if ellipsis, ok := expr.(*ast.Ellipsis); ok {
		elemType := pass.TypesInfo.TypeOf(ellipsis.Elt)

		return "..." + types.TypeString(elemType, qualifier)
	}

	return types.TypeString(infoType, qualifier)
}

func funcKindName(funcDecl *ast.FuncDecl, recvName string) (kind, name string) {
	if recvName != "" {
		return "method", recvName + "." + funcDecl.Name.Name
	}

	return "function", funcDecl.Name.Name
}

func (r *runner) checkType(pass *analysis.Pass, expr ast.Expr, funcDecl *ast.FuncDecl, recvName, role string) {
	infoType := pass.TypesInfo.TypeOf(expr)

	ident := findIdent(expr)
	if ident == nil {

		return
	}

	switch typ := ident.(type) {
	case *ast.SelectorExpr:

		return
	case *ast.Ident:
		if typ.IsExported() {

			return
		}
	}

	identType := pass.TypesInfo.TypeOf(ident)
	if identType == nil {

		return
	}

	errorType := types.Universe.Lookup("error").Type()
	anyType := types.Universe.Lookup("any").Type()

	if types.Identical(identType, errorType) || types.Identical(identType, anyType) {

		return
	}

	if !types.IsInterface(identType) {

		return
	}

	typ := ident.(*ast.Ident)

	kind, name := funcKindName(funcDecl, recvName)
	typeStr := formatType(pass, expr, infoType)

	pass.Report(analysis.Diagnostic{
		Pos:     typ.Pos(),
		Message: fmt.Sprintf("unexported interface '%s' used as %s in exported %s '%s'", typeStr, role, kind, name),
	})
}

func (r *runner) recvName(pass *analysis.Pass, recvType ast.Expr) string {
	inner := recvType

	if star, ok := inner.(*ast.StarExpr); ok {
		inner = star.X
	}

	infoType := pass.TypesInfo.TypeOf(inner)
	if infoType == nil {
		return ""
	}

	return formatType(pass, inner, infoType)
}
