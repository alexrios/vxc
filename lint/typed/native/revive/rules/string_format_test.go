package rules

import (
	"go/ast"
	"go/parser"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

func TestStringFormatVisitorsKeepSeparateFindings(t *testing.T) {
	r := new(StringFormatRule)
	if err := r.Configure(lint.Arguments{[]any{"fmt.Printf[0]", "/^[A-Z]/"}}); err != nil {
		t.Fatal(err)
	}
	first, a := r.NewVisitor(nil, nil)
	second, b := r.NewVisitor(nil, nil)
	for _, v := range []ast.Visitor{first, second} {
		expr, err := parser.ParseExpr(`fmt.Printf("lowercase")`)
		if err != nil {
			t.Fatal(err)
		}
		ast.Walk(v, expr)
	}
	if len(a()) != 1 || len(b()) != 1 || a()[0].Node == b()[0].Node {
		t.Fatal("visitors shared the failure callback")
	}
}
