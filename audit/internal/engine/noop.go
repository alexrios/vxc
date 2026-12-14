package engine

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"strings"
)

type identWalker struct {
	typed *Typed
	out   []ast.Expr
}

func selectorRooted(e ast.Expr) bool {
	switch n := e.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return selectorRooted(n.X)
	}
	return false
}

func (w *identWalker) uses(id *ast.Ident) (types.Object, bool) {
	if w.typed == nil || w.typed.Info == nil {
		return nil, false
	}
	obj, ok := w.typed.Info.Uses[id]
	if !ok {
		return nil, false
	}
	if obj.Pkg() == w.typed.Pkg && w.typed.Fset.Position(obj.Pos()).Filename != w.typed.Fset.Position(id.Pos()).Filename && obj.Pos().IsValid() {
		return nil, false
	}
	return obj, true
}

func (w *identWalker) foreignNamed(t types.Type, at ast.Node) bool {
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() != w.typed.Pkg || !named.Obj().Pos().IsValid() {
		return false
	}
	return w.typed.Fset.Position(named.Obj().Pos()).Filename != w.typed.Fset.Position(at.Pos()).Filename
}

func (w *identWalker) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.Ident:
		if n.Name == "_" || token.Lookup(n.Name) != token.IDENT {
			return nil
		}
		if obj, ok := w.uses(n); ok {
			if _, isVar := obj.(*types.Var); !isVar {
				return nil
			}
		} else if w.typed == nil && (n.Obj == nil || n.Obj.Kind != ast.Var) {
			return nil
		}
		w.out = append(w.out, ast.NewIdent(n.Name))
		return nil
	case *ast.SelectorExpr:
		if !selectorRooted(n) {
			return nil
		}
		if obj, ok := w.uses(n.Sel); ok && !w.foreignNamed(obj.Type(), n) {
			switch obj.Type().Underlying().(type) {
			case *types.Array, *types.Map, *types.Slice, *types.Struct:
				w.out = append(w.out, &ast.CompositeLit{Type: n})
				return nil
			}
		}
		w.out = append(w.out, n)
		return nil
	}
	return w
}

func (c *collector) noopText(list []ast.Stmt) string {
	w := &identWalker{typed: c.cfg.Typed}
	for _, st := range list {
		ast.Walk(w, st)
	}
	if len(w.out) == 0 {
		return ""
	}
	parts := make([]string, len(w.out))
	for i, e := range w.out {
		var buf bytes.Buffer
		if err := printer.Fprint(&buf, c.fset, e); err != nil {
			return ""
		}
		parts[i] = buf.String()
	}
	return strings.TrimSuffix(strings.Repeat("_, ", len(parts)), ", ") + " = " + strings.Join(parts, ", ")
}

func (c *collector) noopFor(operator string, list []ast.Stmt) string {
	switch operator {
	case StatementRemove, BranchIf, BranchElse, BranchCase:
		return c.noopText(list)
	}
	return ""
}
