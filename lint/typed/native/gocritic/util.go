package gocritic

import (
	"go/ast"

	"github.com/go-toolsmith/astequal"
	"golang.org/x/tools/go/ast/astutil"
)

type astSet struct{ items []ast.Node }

func (s *astSet) insert(x ast.Node) bool {
	for _, it := range s.items {
		if astequal.Node(it, x) {
			return false
		}
	}
	s.items = append(s.items, x)
	return true
}

func (s *astSet) clear() { s.items = s.items[:0] }

func qualifiedName(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.SelectorExpr:
		pkg, ok := x.X.(*ast.Ident)
		if !ok {
			return ""
		}
		return pkg.Name + "." + x.Sel.Name
	case *ast.Ident:
		return x.Name
	default:
		return ""
	}
}

func identOf(x ast.Node) *ast.Ident {
	switch x := x.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return identOf(x.Sel)
	case *ast.TypeAssertExpr:
		return identOf(x.X)
	case *ast.IndexExpr:
		return identOf(x.X)
	case *ast.StarExpr:
		return identOf(x.X)
	case *ast.SliceExpr:
		return identOf(x.X)
	default:
		return nil
	}
}

func findNode(root ast.Node, pred func(ast.Node) bool) ast.Node {
	var found ast.Node
	astutil.Apply(root, nil, func(cur *astutil.Cursor) bool {
		if pred(cur.Node()) {
			found = cur.Node()
			return false
		}
		return true
	})
	return found
}

func containsNode(root ast.Node, pred func(ast.Node) bool) bool {
	return findNode(root, pred) != nil
}
