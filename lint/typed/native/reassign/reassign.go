// Package reassign is the reassign analyzer of github.com/curioswitch/go-reassign v0.3.0, owned by vxc: it reports an
// assignment to a package variable of another package whose name matches the pattern, Err.* and EOF by default.
package reassign

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports the reassignments of the hosted reassign with its default pattern.
var Analyzer = analyzer(sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^(Err.*|EOF)$`) }))

// Configure builds the analyzer for the linters.settings.reassign keys: no patterns keeps the default pattern.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ReassignSettings]("reassign", m)
	if err != nil {
		return nil, err
	}
	if len(s.Patterns) == 0 {
		return Analyzer, nil
	}
	re, err := regexp.Compile("^(" + strings.Join(s.Patterns, "|") + ")$")
	if err != nil {
		return nil, err
	}
	return analyzer(func() *regexp.Regexp { return re }), nil
}

func analyzer(pattern func() *regexp.Regexp) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "reassign",
		Doc:      "Checks that package variables are not reassigned",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			in := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			re := pattern()
			in.Preorder([]ast.Node{(*ast.AssignStmt)(nil)}, func(node ast.Node) {
				for _, lhs := range node.(*ast.AssignStmt).Lhs {
					report(pass, lhs, re)
				}
			})
			return nil, nil
		},
	}
}

func report(pass *analysis.Pass, expr ast.Expr, re *regexp.Regexp) {
	switch x := expr.(type) {
	case *ast.SelectorExpr:
		selectIdent, ok := x.X.(*ast.Ident)
		if !ok {
			return
		}
		var pkgPath string
		if selectObj, ok := pass.TypesInfo.Uses[selectIdent]; ok {
			pkg, ok := selectObj.(*types.PkgName)
			if !ok || pkg.Imported() == pass.Pkg {
				return
			}
			pkgPath = pkg.Imported().Path()
		}
		if re.MatchString(x.Sel.Name) || re.MatchString(pkgPath+"."+x.Sel.Name) {
			pass.Reportf(expr.Pos(), "reassigning variable %s in other package %s", x.Sel.Name, selectIdent.Name)
		}
	case *ast.Ident:
		use, ok := pass.TypesInfo.Uses[x].(*types.Var)
		if !ok || use.Pkg() == pass.Pkg || !re.MatchString(x.Name) {
			return
		}
		pass.Reportf(expr.Pos(), "reassigning variable %s from other package %s", x.Name, use.Pkg().Path())
	}
}
