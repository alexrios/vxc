// Package gocyclo is the gocyclo analyzer of github.com/fzipp/gocyclo v0.6.0, owned by vxc: it reports the functions
// whose cyclomatic complexity is above min-complexity, with golangci-lint's gocyclo settings and wording.
package gocyclo

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const defaultMinComplexity = 30

// Analyzer is gocyclo with golangci-lint's default settings.
var Analyzer = New(typedapi.GocycloSettings{})

// New returns the analyzer that reports functions of complexity above min-complexity; nil keeps the default of 30.
func New(s typedapi.GocycloSettings) *analysis.Analyzer {
	limit := defaultMinComplexity
	if s.MinComplexity != nil {
		limit = *s.MinComplexity
	}
	return &analysis.Analyzer{
		Name: "gocyclo",
		Doc:  "Computes and checks the cyclomatic complexity of functions",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				for _, st := range stats(f) {
					if st.complexity > limit {
						pass.Report(analysis.Diagnostic{
							Pos:     st.pos,
							Message: fmt.Sprintf("cyclomatic complexity %d of func `%s` is high (> %d)", st.complexity, st.name, limit),
						})
					}
				}
			}
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the linters.settings.gocyclo entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GocycloSettings]("gocyclo", m)
	if err != nil {
		return nil, fmt.Errorf("gocyclo settings: %w", err)
	}
	return New(s), nil
}

type stat struct {
	name       string
	complexity int
	pos        token.Pos
}

func stats(f *ast.File) []stat {
	var out []stat
	add := func(node ast.Node, name string, doc *ast.CommentGroup) {
		if ignored(doc) {
			return
		}
		out = append(out, stat{name: name, complexity: complexity(node), pos: node.Pos()})
	}
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			add(decl, funcName(decl), decl.Doc)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, value := range valueSpec.Values {
					if funcLit, ok := value.(*ast.FuncLit); ok {
						add(funcLit, valueSpec.Names[0].Name, decl.Doc)
					}
				}
			}
		}
	}
	return out
}

func ignored(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for _, c := range doc.List {
		if strings.HasPrefix(c.Text, "//gocyclo:") && strings.TrimSpace(strings.TrimPrefix(c.Text, "//gocyclo:")) == "ignore" {
			return true
		}
	}
	return false
}

func funcName(fn *ast.FuncDecl) string {
	if fn.Recv != nil && fn.Recv.NumFields() > 0 {
		return fmt.Sprintf("(%s).%s", recvString(fn.Recv.List[0].Type), fn.Name.Name)
	}
	return fn.Name.Name
}

func recvString(recv ast.Expr) string {
	switch t := recv.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + recvString(t.X)
	case *ast.IndexExpr:
		return recvString(t.X)
	case *ast.IndexListExpr:
		return recvString(t.X)
	}
	return "BADRECV"
}

func complexity(fn ast.Node) int {
	v := &complexityVisitor{complexity: 1}
	ast.Walk(v, fn)
	return v.complexity
}

type complexityVisitor struct {
	complexity int
}

func (v *complexityVisitor) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
		v.complexity++
	case *ast.CaseClause:
		if n.List != nil {
			v.complexity++
		}
	case *ast.CommClause:
		if n.Comm != nil {
			v.complexity++
		}
	case *ast.BinaryExpr:
		if n.Op == token.LAND || n.Op == token.LOR {
			v.complexity++
		}
	}
	return v
}
