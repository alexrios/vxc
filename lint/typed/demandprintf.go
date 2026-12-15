package typed

import (
	"bytes"
	"go/ast"
	"go/version"
	"slices"

	vx "github.com/versatile-sh/vxc/parser/ast"
)

type printfDemand struct {
	open    bool
	methods []variadicMethod
	targets []demandUnit
}

type variadicMethod struct{ name, elem string }

func (p *printfDemand) openedBy(n *node, src []byte) {
	p.open = p.open || version.Compare(n.goVersion(), "go1.26") >= 0 || bytes.Contains(src, []byte("//go:build")) && bytes.Contains(src, []byte("go1."))
}

func (p *printfDemand) target(name string, unit demandUnit) {
	uses := slices.Clone(unit.names)
	if unit.recv != "" {
		uses = append(uses, unit.recv)
	}
	slices.Sort(uses)
	p.targets = append(p.targets, demandUnit{names: []string{name}, uses: slices.Compact(uses)})
}

func (p *printfDemand) units(units []demandUnit) []demandUnit {
	out := append(units, p.targets...)
	if !p.open || len(p.methods) == 0 {
		return out
	}
	declared := map[string]bool{}
	all := map[string]bool{}
	for _, u := range units {
		for _, s := range u.names {
			declared[s], all[s] = true, true
		}
		if u.recv != "" {
			all[u.recv] = true
		}
		for _, s := range u.uses {
			all[s] = true
		}
	}
	var names []string
	for _, m := range p.methods {
		if !notInterface[m.elem] || declared[m.elem] {
			names = append(names, m.name)
		}
	}
	if len(names) == 0 {
		return out
	}
	slices.Sort(names)
	return append(out, demandUnit{names: slices.Compact(names), uses: sortedKeys(all)})
}

func sortedKeys(m map[string]bool) []string {
	return slices.Sorted(func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	})
}

func (p *printfDemand) astMethods(f *ast.File) {
	ast.Inspect(f, func(x ast.Node) bool {
		it, ok := x.(*ast.InterfaceType)
		if !ok || it.Methods == nil {
			return true
		}
		for _, m := range it.Methods.List {
			ft, ok := m.Type.(*ast.FuncType)
			if !ok || len(m.Names) == 0 {
				continue
			}
			if elem, ok := astVariadic(ft); ok {
				p.methods = append(p.methods, variadicMethod{m.Names[0].Name, elem})
			}
		}
		return true
	})
}

func astVariadic(ft *ast.FuncType) (elem string, ok bool) {
	if ft.Params == nil || len(ft.Params.List) == 0 {
		return "", false
	}
	ell, ok := ft.Params.List[len(ft.Params.List)-1].Type.(*ast.Ellipsis)
	if !ok {
		return "", false
	}
	if id, ok := ell.Elt.(*ast.Ident); ok {
		elem = id.Name
	}
	return elem, true
}

func (p *printfDemand) astTargets(unit demandUnit, nodes ...ast.Node) {
	for _, n := range nodes {
		ast.Inspect(n, func(x ast.Node) bool {
			as, ok := x.(*ast.AssignStmt)
			if !ok || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for i, r := range as.Rhs {
				lit, ok := r.(*ast.FuncLit)
				if !ok {
					continue
				}
				if _, ok := astVariadic(lit.Type); !ok {
					continue
				}
				switch l := as.Lhs[i].(type) {
				case *ast.Ident:
					p.target(l.Name, unit)
				case *ast.SelectorExpr:
					p.target(l.Sel.Name, unit)
				}
			}
			return true
		})
	}
}

func (s *declScanner) variadic(ft vx.NodeID) (elem string, ok bool) {
	f := s.f
	params := f.FuncType(ft).Params()
	if params == 0 {
		return "", false
	}
	list := f.FieldList(params).List()
	if len(list) == 0 {
		return "", false
	}
	t := f.Field(list[len(list)-1]).Type()
	if f.Kind[t] != vx.KindEllipsis {
		return "", false
	}
	if e := f.Ellipsis(t).Elt(); e != 0 && f.Kind[e] == vx.KindIdent {
		elem = s.ident(e)
	}
	return elem, true
}

func (s *declScanner) methods(p *printfDemand) {
	f := s.f
	s.w.Walk(f, 1, func(id vx.NodeID) bool {
		if f.Kind[id] != vx.KindInterfaceType || f.InterfaceType(id).Methods() == 0 {
			return true
		}
		for _, m := range f.FieldList(f.InterfaceType(id).Methods()).List() {
			m := f.Field(m)
			if len(m.Names()) == 0 || f.Kind[m.Type()] != vx.KindFuncType {
				continue
			}
			if elem, ok := s.variadic(m.Type()); ok {
				p.methods = append(p.methods, variadicMethod{s.ident(m.Names()[0]), elem})
			}
		}
		return true
	}, nil)
}

func (s *declScanner) targets(p *printfDemand, unit demandUnit) {
	f := s.f
	for _, id := range s.assigns {
		as := f.AssignStmt(id)
		lhs, rhs := as.Lhs(), as.Rhs()
		if len(lhs) != len(rhs) {
			continue
		}
		for i, r := range rhs {
			if f.Kind[r] != vx.KindFuncLit {
				continue
			}
			if _, ok := s.variadic(f.FuncLit(r).Type()); !ok {
				continue
			}
			switch l := lhs[i]; f.Kind[l] {
			case vx.KindIdent:
				p.target(s.ident(l), unit)
			case vx.KindSelectorExpr:
				p.target(s.ident(f.SelectorExpr(l).Sel()), unit)
			}
		}
	}
}
