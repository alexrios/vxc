package native_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandBuiltInterfacesAreCompleted(t *testing.T) {
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, p, nil, 0)
		if perr != nil {
			return perr
		}
		for _, pos := range uncompletedInterfaces(f) {
			t.Errorf("%s: types.NewInterfaceType without Complete(): analyzers run on many packages at once, and go/types completes the interface lazily on first use, which races", fset.Position(pos))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUncompletedInterfacesFindsTheMissingCall(t *testing.T) {
	src := `package p

import "go/types"

var done = types.NewInterfaceType(nil, nil).Complete()

func later() *types.Interface {
	i := types.NewInterfaceType(nil, nil)
	i.Complete()
	return i
}

func missing() *types.Interface {
	return types.NewInterfaceType(nil, nil)
}
`
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(uncompletedInterfaces(f)); got != 1 {
		t.Fatalf("uncompletedInterfaces found %d calls, want only the one in missing", got)
	}
}

func uncompletedInterfaces(f *ast.File) []token.Pos {
	completed := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Complete" {
				if id, ok := sel.X.(*ast.Ident); ok {
					completed[id.Name] = true
				}
			}
		}
		return true
	})
	var out []token.Pos
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		defer func() { stack = append(stack, n) }()
		call, ok := n.(*ast.CallExpr)
		if !ok || !isNewInterfaceType(call) {
			return true
		}
		if len(stack) > 0 {
			if sel, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok && sel.Sel.Name == "Complete" {
				return true
			}
			if name := assignedTo(stack[len(stack)-1], call); name != "" && completed[name] {
				return true
			}
		}
		out = append(out, call.Pos())
		return true
	})
	return out
}

func isNewInterfaceType(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "NewInterfaceType"
}

func assignedTo(parent ast.Node, call *ast.CallExpr) string {
	switch p := parent.(type) {
	case *ast.AssignStmt:
		for i, r := range p.Rhs {
			if r == call && i < len(p.Lhs) {
				if id, ok := p.Lhs[i].(*ast.Ident); ok {
					return id.Name
				}
			}
		}
	case *ast.ValueSpec:
		for i, v := range p.Values {
			if v == call && i < len(p.Names) {
				return p.Names[i].Name
			}
		}
	}
	return ""
}
