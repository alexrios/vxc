package oracletest

import (
	"go/types"
	"reflect"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/objectpath"
)

type factKey struct {
	obj types.Object
	typ reflect.Type
}

type importKey struct {
	pkg  string
	path objectpath.Path
	typ  reflect.Type
}

type factSpace struct {
	mu      sync.Mutex
	local   map[*types.Package]map[factKey]analysis.Fact
	imports map[importKey]analysis.Fact
}

func newFactSpace() *factSpace {
	return &factSpace{
		local:   make(map[*types.Package]map[factKey]analysis.Fact),
		imports: make(map[importKey]analysis.Fact),
	}
}

func (k factKey) exported(pkg *types.Package) (importKey, bool) {
	key := importKey{pkg: pkg.Path(), typ: k.typ}
	if k.obj != nil {
		path, err := objectpath.For(k.obj)
		if err != nil {
			return importKey{}, false
		}
		key.path = path
	}
	return key, true
}

func (s *factSpace) put(pkg *types.Package, obj types.Object, fact analysis.Fact) {
	k := factKey{obj, reflect.TypeOf(fact)}
	key, ok := k.exported(pkg)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.local[pkg][k] = fact
	if ok {
		s.imports[key] = fact
	}
}

func (s *factSpace) get(pkg *types.Package, obj types.Object, into analysis.Fact) bool {
	k := factKey{obj, reflect.TypeOf(into)}
	s.mu.Lock()
	defer s.mu.Unlock()
	var stored analysis.Fact
	if facts, ok := s.local[pkg]; ok {
		stored = facts[k]
	} else if key, ok := k.exported(pkg); ok {
		stored = s.imports[key]
	}
	if stored == nil {
		return false
	}
	reflect.ValueOf(into).Elem().Set(reflect.ValueOf(stored).Elem())
	return true
}

func (s *factSpace) install(pass *analysis.Pass) {
	s.mu.Lock()
	if s.local[pass.Pkg] == nil {
		s.local[pass.Pkg] = make(map[factKey]analysis.Fact)
	}
	s.mu.Unlock()
	pass.ExportPackageFact = func(f analysis.Fact) {
		s.put(pass.Pkg, nil, f)
	}
	pass.ImportPackageFact = func(pkg *types.Package, f analysis.Fact) bool {
		return s.get(pkg, nil, f)
	}
	pass.ExportObjectFact = func(obj types.Object, f analysis.Fact) {
		s.put(pass.Pkg, obj, f)
	}
	pass.ImportObjectFact = func(obj types.Object, f analysis.Fact) bool {
		return obj.Pkg() != nil && s.get(obj.Pkg(), obj, f)
	}
}

func (s *factSpace) of(pkg *types.Package) (objs []analysis.ObjectFact, pkgs []analysis.PackageFact) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, f := range s.local[pkg] {
		if k.obj == nil {
			pkgs = append(pkgs, analysis.PackageFact{Package: pkg, Fact: f})
		} else {
			objs = append(objs, analysis.ObjectFact{Object: k.obj, Fact: f})
		}
	}
	return objs, pkgs
}
