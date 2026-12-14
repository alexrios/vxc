// Package checkexpr serializes expression checks that mutate a shared package scope.
package checkexpr

import (
	"go/ast"
	"go/token"
	"go/types"
	"sync"

	"golang.org/x/tools/go/analysis"
)

var mu sync.Mutex

// Check protects the scope tree when types.CheckExpr adds a function literal's scope.
func Check(fset *token.FileSet, pkg *types.Package, pos token.Pos, expr ast.Expr, info *types.Info) error {
	mu.Lock()
	defer mu.Unlock()
	return types.CheckExpr(fset, pkg, pos, expr, info)
}

// Guard serializes hosted checks that call types.CheckExpr directly.
func Guard(a *analysis.Analyzer) *analysis.Analyzer {
	b := *a
	b.Run = func(pass *analysis.Pass) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		return a.Run(pass)
	}
	return &b
}
