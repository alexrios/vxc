package checkexpr

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestHostedAndNativeChecksSharePackageScopes(t *testing.T) {
	fset := token.NewFileSet()
	pkg := types.NewPackage("example.com/p", "p")
	expr, err := parser.ParseExprFrom(fset, "p.go", "func() int { return 1 }", 0)
	if err != nil {
		t.Fatal(err)
	}
	hosted := Guard(&analysis.Analyzer{Run: func(pass *analysis.Pass) (any, error) {
		return nil, types.CheckExpr(pass.Fset, pass.Pkg, token.NoPos, expr, nil)
	}})
	var group sync.WaitGroup
	for range 32 {
		group.Go(func() {
			if _, err := hosted.Run(&analysis.Pass{Fset: fset, Pkg: pkg}); err != nil {
				t.Error(err)
			}
		})
		group.Go(func() {
			info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
			if err := Check(fset, pkg, token.NoPos, expr, info); err != nil {
				t.Error(err)
			} else if info.TypeOf(expr) == nil {
				t.Error("missing function type")
			}
		})
	}
	group.Wait()
	if got := pkg.Scope().NumChildren(); got != 64 {
		t.Errorf("got %d function scopes, want 64", got)
	}
}
