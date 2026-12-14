package lint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

type traceVisitor struct {
	nodes    []ast.Node
	skip     ast.Node
	delegate ast.Node
	child    *traceVisitor
}

func (v *traceVisitor) Visit(n ast.Node) ast.Visitor {
	v.nodes = append(v.nodes, n)
	if n == nil || n == v.skip {
		return nil
	}
	if n == v.delegate {
		return v.child
	}
	return v
}

func TestSharedWalkPreservesEachVisitorTraversal(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", "package p; func f(){ if x { a() }; b() }; func g(){ c() }", 0)
	if err != nil {
		t.Fatal(err)
	}
	body := f.Decls[0].(*ast.FuncDecl).Body
	visitors := func() []*traceVisitor {
		return []*traceVisitor{
			{skip: body.List[0]}, {delegate: body, child: &traceVisitor{skip: body.List[1]}}, {}, {skip: body},
		}
	}
	got, want := visitors(), visitors()
	shared := &sharedVisitor{}
	for i, v := range got {
		ast.Walk(want[i], f)
		shared.vs = append(shared.vs, v)
	}
	ast.Walk(shared, f)
	for i, v := range got {
		if !slices.Equal(v.nodes, want[i].nodes) || v.child != nil && !slices.Equal(v.child.nodes, want[i].child.nodes) {
			t.Errorf("visitor %d received a different sequence in the shared walk", i)
		}
	}
}
