package issue

import (
	"go/ast"
	"go/token"
	"testing"
)

func TestNewWithoutAFileReturnsAnIssueThatIsNeverReported(t *testing.T) {
	t.Parallel()
	got := New(nil, &ast.Ident{Name: "x"}, "G101", "message", High, High)
	if got == nil || got.File != "" || got.Pos.IsValid() {
		t.Fatalf("New(nil, ...) = %+v, want an empty issue", got)
	}
}

func TestNewKeepsTheNodePosition(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	tf := fset.AddFile("a.go", -1, 100)
	tf.SetLinesForContent([]byte("package a\n\nvar x = 1\n"))
	node := &ast.Ident{NamePos: tf.Pos(15), Name: "x"}
	got := New(tf, node, "G101", "message", High, High)
	if got.Pos != node.Pos() || got.Line != "3" || got.Col != "5" {
		t.Fatalf("New = %+v, want the position of x at 3:5", got)
	}
}
