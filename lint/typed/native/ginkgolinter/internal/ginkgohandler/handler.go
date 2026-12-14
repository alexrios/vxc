package ginkgohandler

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
)

const (
	importPath   = `"github.com/onsi/ginkgo"`
	importPathV2 = `"github.com/onsi/ginkgo/v2"`

	focusSpec = "Focus"
)

// Handler recognises one kind of gomega or ginkgo call.
type Handler interface {
	HandleGinkgoSpecs(ast.Expr, config.Config, *analysis.Pass) bool
	getFocusContainerName(*ast.CallExpr) (bool, *ast.Ident)
	isWrapContainer(*ast.CallExpr) bool
	isFocusSpec(ident ast.Expr) bool
}

// GetGinkgoHandler returns the ginkgo handler.
func GetGinkgoHandler(file *ast.File) Handler {
	for _, imp := range file.Imports {
		switch imp.Path.Value {
		case importPath, importPathV2:
			switch name := imp.Name.String(); name {
			case ".":
				return dotHandler{}
			case "<nil>":
				return nameHandler("ginkgo")
			default:
				return nameHandler(name)
			}

		default:
			continue
		}
	}

	return nil
}
