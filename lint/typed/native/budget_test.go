package native_test

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"

	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native/s1000"
	"github.com/versatile-sh/vxc/lint/typed/native/s1029"
	"github.com/versatile-sh/vxc/lint/typed/native/s1040"
)

func budgetSource() string {
	var b strings.Builder
	b.WriteString("package p\n\ntype I interface{ M() }\n\n")
	for i := range 200 {
		fmt.Fprintf(&b, "func f%[1]d(ch chan int, i I, s string) int {\n\tselect {\n\tcase v := <-ch:\n\t\t_ = v\n\t}\n\t_ = i.(I)\n\tn := 0\n\tfor range []rune(s) {\n\t\tn++\n\t}\n\treturn n + %[1]d\n}\n\n", i)
	}
	return b.String()
}

func typedPackage(t *testing.T, src string) *analysis.Pass {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}, Implicits: map[ast.Node]types.Object{}, Scopes: map[ast.Node]*types.Scope{}}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	pass := &analysis.Pass{Fset: fset, Files: []*ast.File{f}, Pkg: pkg, TypesInfo: info, ResultOf: map[*analysis.Analyzer]any{}, Report: func(analysis.Diagnostic) {}, ReadFile: func(string) ([]byte, error) { return []byte(src), nil }}
	res, err := inspect.Analyzer.Run(pass)
	if err != nil {
		t.Fatal(err)
	}
	pass.ResultOf[inspect.Analyzer] = res
	return pass
}

func TestTypedRulesStayWithinTheirAllocationBudgetPerNode(t *testing.T) {
	pass := typedPackage(t, budgetSource())
	nodes := 0
	ast.Inspect(pass.Files[0], func(ast.Node) bool { nodes++; return true })
	for _, c := range []struct {
		a      *analysis.Analyzer
		budget float64
	}{{s1000.Analyzer, 0.001}, {s1029.Analyzer, 0.03}, {s1040.Analyzer, 0.3}} {
		if !oracletest.Selected(t, c.a.Name) {
			continue
		}
		allocs := testing.AllocsPerRun(5, func() {
			if _, err := c.a.Run(pass); err != nil {
				t.Fatal(err)
			}
		})
		per := allocs / float64(nodes)
		t.Logf("%s: %.0f allocs, %d nodes, %.4f per node", c.a.Name, allocs, nodes, per)
		if per > c.budget {
			t.Errorf("%s allocates %.4f per node, budget %.4f", c.a.Name, per, c.budget)
		}
	}
}
