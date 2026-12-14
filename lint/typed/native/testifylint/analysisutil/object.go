package analysisutil

import (
	"go/ast"
	"go/types"
)

// ObjectOf looks up a package-level name in the current package or one of its direct imports.
func ObjectOf(pkg *types.Package, objPkg, objName string) types.Object {
	if pkg.Path() == objPkg {
		return pkg.Scope().Lookup(objName)
	}

	for _, i := range pkg.Imports() {
		if trimVendor(i.Path()) == objPkg {
			return i.Scope().Lookup(objName)
		}
	}
	return nil
}

// IsObj reports whether the expression is an identifier bound to the expected object.
func IsObj(typesInfo *types.Info, expr ast.Expr, expected types.Object) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}

	obj := typesInfo.ObjectOf(id)
	return obj == expected
}
