package typed

import (
	"maps"
	"slices"
	"sync"

	vx "github.com/versatile-sh/vxc/parser/ast"
	"github.com/versatile-sh/vxc/parser/syntax"
)

type declScanner struct {
	p     syntax.Parser
	lazy  syntax.Parser
	w     vx.Walker
	f     *vx.File
	names []string
	stamp []uint32
	epoch uint32
	ids   []uint32

	assigns []vx.NodeID
}

var scanners = sync.Pool{New: func() any { return &declScanner{p: syntax.Parser{Bodies: syntax.All}} }}

func (n *node) fastScan() (demandScan, bool) {
	s := scanners.Get().(*declScanner)
	defer scanners.Put(s)
	var out demandScan
	var extra printfDemand
	root := !n.declared()
	var seeds map[string]bool
	if root {
		seeds = map[string]bool{}
	}
	for _, name := range n.files() {
		src, err := n.readSource(name)
		if err != nil {
			return demandScan{}, false
		}
		if !s.parse(src) {
			return demandScan{}, false
		}
		if root {
			s.begin()
			s.collect(1)
			for _, id := range s.ids {
				seeds[s.name(id)] = true
			}
			continue
		}
		out.units = s.units(out.units, &extra)
		extra.openedBy(n, src)
		s.methods(&extra)
	}
	out.units = extra.units(out.units)
	out.seeds = slices.Sorted(maps.Keys(seeds))
	return out, true
}

func (s *declScanner) parse(src []byte) bool {
	f, err := s.p.Parse(src)
	if err != nil || f == nil || f.Aborted {
		return false
	}
	s.use(f)
	return true
}

func (s *declScanner) use(f *vx.File) {
	s.f = f
	s.names = slices.Grow(s.names[:0], len(f.NameOff))[:len(f.NameOff)]
	clear(s.names)
	s.stamp = slices.Grow(s.stamp[:0], len(f.NameOff))[:len(f.NameOff)]
	clear(s.stamp)
	s.epoch = 0
}

func (s *declScanner) name(id uint32) string {
	if s.names[id] == "" {
		s.names[id] = string(s.f.Name(id))
	}
	return s.names[id]
}

func (s *declScanner) units(out []demandUnit, extra *printfDemand) []demandUnit {
	add := func(u demandUnit) {
		out = append(out, u)
		s.targets(extra, u)
	}
	f := s.f
	for _, d := range f.Root(1).Decls() {
		switch f.Kind[d] {
		case vx.KindFuncDecl:
			fd := f.FuncDecl(d)
			s.begin()
			s.collect(d)
			add(demandUnit{names: []string{s.ident(fd.Name())}, recv: s.recv(fd), body: fd.Body() != 0 && !s.generic(fd), uses: s.end()})
		case vx.KindGenDecl:
			for _, spec := range f.GenDecl(d).Specs() {
				switch f.Kind[spec] {
				case vx.KindTypeSpec:
					ts := f.TypeSpec(spec)
					s.begin()
					s.collect(ts.TypeParams())
					s.collect(ts.Type())
					add(demandUnit{names: []string{s.ident(ts.Name())}, uses: s.end()})
				case vx.KindValueSpec:
					vs := f.ValueSpec(spec)
					ids := vs.Names()
					names := make([]string, len(ids))
					for i, id := range ids {
						names[i] = s.ident(id)
					}
					s.begin()
					s.collect(vs.Type())
					for _, v := range vs.Values() {
						s.collect(v)
					}
					add(demandUnit{names: names, uses: s.end()})
				}
			}
		}
	}
	return out
}

func (s *declScanner) ident(id vx.NodeID) string { return s.name(s.f.Ident(id).NameID()) }

func (s *declScanner) begin() {
	s.epoch++
	s.ids, s.assigns = s.ids[:0], s.assigns[:0]
}

func (s *declScanner) collect(id vx.NodeID) {
	if id == 0 {
		return
	}
	f := s.f
	s.w.Walk(f, id, func(c vx.NodeID) bool {
		if f.Kind[c] == vx.KindAssignStmt {
			s.assigns = append(s.assigns, c)
		}
		if f.Kind[c] == vx.KindIdent {
			nid := f.Ident(c).NameID()
			if s.stamp[nid] != s.epoch+1 {
				s.stamp[nid] = s.epoch + 1
				s.ids = append(s.ids, nid)
			}
		}
		return true
	}, nil)
}

func (s *declScanner) end() []string {
	out := make([]string, len(s.ids))
	for i, id := range s.ids {
		out[i] = s.name(id)
	}
	slices.Sort(out)
	return out
}

func (s *declScanner) recv(fd vx.FuncDecl) string {
	id := s.recvType(fd)
	if id == 0 || s.f.Kind[id] != vx.KindIdent {
		return ""
	}
	return s.ident(id)
}

func (s *declScanner) recvType(fd vx.FuncDecl) vx.NodeID {
	f := s.f
	if fd.Recv() == 0 {
		return 0
	}
	list := f.FieldList(fd.Recv()).List()
	if len(list) == 0 {
		return 0
	}
	t := f.Field(list[0]).Type()
	for {
		switch f.Kind[t] {
		case vx.KindStarExpr:
			t = f.StarExpr(t).X()
		case vx.KindParenExpr:
			t = f.ParenExpr(t).X()
		case vx.KindIndexExpr:
			t = f.IndexExpr(t).X()
		case vx.KindIndexListExpr:
			t = f.IndexListExpr(t).X()
		default:
			return t
		}
	}
}

func (s *declScanner) generic(fd vx.FuncDecl) bool {
	f := s.f
	if f.FuncType(fd.Type()).TypeParams() != 0 {
		return true
	}
	if fd.Recv() == 0 {
		return false
	}
	list := f.FieldList(fd.Recv()).List()
	if len(list) == 0 {
		return false
	}
	t := f.Field(list[0]).Type()
	for {
		switch f.Kind[t] {
		case vx.KindStarExpr:
			t = f.StarExpr(t).X()
		case vx.KindParenExpr:
			t = f.ParenExpr(t).X()
		case vx.KindIndexExpr, vx.KindIndexListExpr:
			return true
		default:
			return false
		}
	}
}
