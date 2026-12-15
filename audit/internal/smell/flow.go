package smell

import (
	"go/ast"
	"slices"
)

type flow struct {
	fd    *ast.FuncDecl
	built bool
	defs  []def
	plain map[string]bool
}

type def struct {
	name  string
	rhs   ast.Expr
	param bool
	call  bool
	unset bool
}

func (fl *flow) index() {
	if fl.built {
		return
	}
	fl.built = true
	fl.plain = map[string]bool{}
	ast.Inspect(fl.fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			call := hasCall(x.Rhs)
			for i, l := range x.Lhs {
				if id, ok := l.(*ast.Ident); ok && indexOf(x.Lhs[:i], id.Name) < 0 {
					fl.bind(id.Name, i, len(x.Lhs), x.Rhs, call)
				}
			}
		case *ast.ValueSpec:
			call := hasCall(x.Values)
			for i, id := range x.Names {
				fl.bind(id.Name, i, len(x.Names), x.Values, call)
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{x.Key, x.Value} {
				if id, ok := e.(*ast.Ident); ok {
					fl.defs = append(fl.defs, def{name: id.Name})
				}
			}
		case *ast.Field:
			param := slices.Contains(fl.fd.Type.Params.List, x)
			for _, id := range x.Names {
				fl.defs = append(fl.defs, def{name: id.Name, param: param})
			}
		}
		return true
	})
}

func (fl *flow) bind(name string, i, n int, rhs []ast.Expr, call bool) {
	d := def{name: name, call: call, unset: len(rhs) == 0}
	if r := pick(rhs, i, n); len(r) == 1 {
		d.rhs = r[0]
	}
	fl.defs = append(fl.defs, d)
}
