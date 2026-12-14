// Package mirror is the mirror linter of github.com/butuzov/mirror v1.3.3 (MIT), ported to vxc: a call that converts
// its argument to []byte or string only to reach the mirror function, as upstream reports it.
package mirror

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports wrong mirror patterns of bytes and strings usage under the name mirror.
var Analyzer = &analysis.Analyzer{
	Name: "mirror",
	Doc:  "reports wrong mirror patterns of bytes/strings usage",
	Run:  run,
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
	},
}

func run(pass *analysis.Pass) (any, error) {
	c := newChecker(pass.TypesInfo, pass.Fset,
		bytesFunctions(), bytesBufferMethods(),
		regexpFunctions(), regexpRegexpMethods(),
		stringFunctions(), stringsBuilderMethods(),
		maphashMethods(), maphashFunctions(),
		bufioMethods(), httpTestMethods(),
		osFileMethods(), utf8Functions(),
	)

	ins := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	imports := loadImports(pass.Fset, ins)

	var violations []*violation
	ins.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		callExpr := n.(*ast.CallExpr)
		fileName := pass.Fset.Position(callExpr.Pos()).Filename

		switch expr := callExpr.Fun.(type) {
		case *ast.SelectorExpr:
			x, ok := expr.X.(*ast.Ident)
			if !ok {
				return
			}
			name := expr.Sel.Name

			if pkg, ok := imports.lookup(fileName, x.Name); ok {
				if v := c.match(pkg, name); v != nil {
					if args, found := c.handle(v, callExpr); found {
						violations = append(violations, v.with(c.printNode(expr.X), callExpr, args))
					}
					return
				}
			}

			tv := pass.TypesInfo.Types[expr.X]
			if !tv.IsValue() || tv.Type == nil {
				return
			}

			for _, v := range c.matches(cleanAsterisk(tv.Type.String()), name) {
				if args, found := c.handle(v, callExpr); found {
					violations = append(violations, v.with(c.printNode(expr.X), callExpr, args))
					return
				}
			}

		case *ast.Ident:
			if pkg, ok := imports.lookup(fileName, "."); ok {
				if v := c.match(pkg, expr.Name); v != nil {
					if args, found := c.handle(v, callExpr); found {
						violations = append(violations, v.with(nil, callExpr, args))
					}
					return
				}
			}
		}
	})

	for _, v := range violations {
		pass.Report(v.diagnostic(pass.Fset))
	}

	return nil, nil
}

func cleanAsterisk(s string) string {
	return strings.TrimPrefix(s, "*")
}
