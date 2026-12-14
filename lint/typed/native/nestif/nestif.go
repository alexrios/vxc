// Package nestif is the nestif analyzer of github.com/nakabonne/nestif v0.3.1, owned by vxc: it reports if statements
// whose nested blocks reach the complexity limit, with golangci-lint's nestif settings and wording.
package nestif

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const defaultMinComplexity = 5

// Analyzer is nestif with golangci-lint's default settings.
var Analyzer = New(typedapi.NestifSettings{})

// New returns the analyzer that reports if statements of complexity above min-complexity; nil keeps the default of 5.
func New(s typedapi.NestifSettings) *analysis.Analyzer {
	limit := defaultMinComplexity
	if s.MinComplexity != nil {
		limit = *s.MinComplexity
	}
	return &analysis.Analyzer{
		Name: "nestif",
		Doc:  "reports if statements with complex nested blocks, with golangci-lint's nestif settings and wording",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				tf := pass.Fset.File(f.Pos())
				ast.Inspect(f, func(n ast.Node) bool {
					fn, ok := n.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						return true
					}
					for _, stmt := range fn.Body.List {
						ast.Inspect(stmt, func(n ast.Node) bool {
							ifStmt, ok := n.(*ast.IfStmt)
							if !ok {
								return true
							}
							if c := complexity(ifStmt); c >= limit {
								pass.Report(analysis.Diagnostic{
									Pos:     tf.LineStart(tf.Line(ifStmt.Pos())),
									Message: message(c, ifStmt.Cond, pass.Fset),
								})
							}
							return false
						})
					}
					return true
				})
			}
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the linters.settings.nestif entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.NestifSettings]("nestif", m)
	if err != nil {
		return nil, fmt.Errorf("nestif settings: %w", err)
	}
	return New(s), nil
}

type visitor struct {
	complexity int
	nesting    int
	elseifs    map[*ast.IfStmt]bool
}

func complexity(stmt *ast.IfStmt) int {
	v := &visitor{elseifs: map[*ast.IfStmt]bool{}}
	ast.Walk(v, stmt)
	return v.complexity
}

func (v *visitor) Visit(n ast.Node) ast.Visitor {
	ifStmt, ok := n.(*ast.IfStmt)
	if !ok {
		return v
	}
	if v.elseifs[ifStmt] {
		v.complexity++
	} else {
		v.complexity += v.nesting
	}
	v.nesting++
	ast.Walk(v, ifStmt.Body)
	v.nesting--
	switch t := ifStmt.Else.(type) {
	case *ast.BlockStmt:
		v.complexity++
		v.nesting++
		ast.Walk(v, t)
		v.nesting--
	case *ast.IfStmt:
		v.elseifs[t] = true
		ast.Walk(v, t)
	}
	return nil
}

func message(complexity int, cond ast.Expr, fset *token.FileSet) string {
	b := new(bytes.Buffer)
	_ = (&printer.Config{}).Fprint(b, fset, cond)
	return fmt.Sprintf("`if %s` has complex nested blocks (complexity: %d)", b.String(), complexity)
}
