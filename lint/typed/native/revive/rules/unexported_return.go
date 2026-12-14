package rules

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/typeparams"
)

// UnexportedReturnRule warns when a public function returns an unexported type.
type UnexportedReturnRule struct{}

// Apply applies the rule to given file.
func (*UnexportedReturnRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	if !file.IsImportable() {

		return nil
	}

	var failures []lint.Failure

	for _, decl := range file.AST.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		if fn.Type.Results == nil {
			continue
		}

		if !fn.Name.IsExported() {
			continue
		}

		thing := "func"
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			thing = "method"
			if !ast.IsExported(typeparams.ReceiverType(fn)) {

				continue
			}
		}

		for _, ret := range fn.Type.Results.List {
			typ := file.Pkg.TypeOf(ret.Type)
			if exportedType(typ) {
				continue
			}

			failures = append(failures, lint.Failure{
				Category:   lint.FailureCategoryUnexportedTypeInAPI,
				Node:       ret.Type,
				Confidence: 0.8,
				Failure: fmt.Sprintf("exported %s %s returns unexported type %s, which can be annoying to use",
					thing, fn.Name.Name, types.TypeString(typ, func(pkg *types.Package) string {
						if pkg == file.Pkg.TypesPkg() {
							return pkg.Name()
						}
						return pkg.Path()
					})),
			})

			break
		}
	}

	return failures
}

// Name returns the rule name.
func (*UnexportedReturnRule) Name() string {
	return "unexported-return"
}

func exportedType(typ types.Type) bool {
	switch t := typ.(type) {
	case *types.Alias:
		return exportedTypeName(t.Obj())
	case *types.Named:
		return exportedTypeName(t.Obj())
	case *types.Map:
		return exportedType(t.Key()) && exportedType(t.Elem())
	case interface {
		Elem() types.Type
	}:
		return exportedType(t.Elem())
	}

	return true
}

func exportedTypeName(obj *types.TypeName) bool {

	return obj.Pkg() == nil || obj.Exported()
}
