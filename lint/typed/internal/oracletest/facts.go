package oracletest

import (
	"fmt"
	"go/types"
	"slices"

	upstream "github.com/versatile-sh/vxc/tools/staticcheck/analysis/facts/deprecated"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/deprecated"
)

var facts = map[string]func(*analysis.Pass) (hosted, native []string){"SA1019": deprecatedFacts}

func closure(pkg *types.Package, seen map[*types.Package]bool) {
	if seen[pkg] {
		return
	}
	seen[pkg] = true
	for _, p := range pkg.Imports() {
		closure(p, seen)
	}
}

type candidates struct {
	objects map[types.Object]bool
	types   map[types.Type]bool
}

func (c *candidates) object(obj types.Object) {
	if obj == nil || c.objects[obj] {
		return
	}
	c.objects[obj] = true
	c.typ(obj.Type())
	if tn, ok := obj.(*types.TypeName); ok {
		if named, ok := tn.Type().(*types.Named); ok {
			for m := range named.Methods() {
				c.object(m)
			}
		}
	}
}

func (c *candidates) typ(t types.Type) {
	if t == nil || c.types[t] {
		return
	}
	c.types[t] = true
	switch t := t.(type) {
	case *types.Named:
		c.object(t.Obj())
		c.typ(t.Underlying())
	case *types.Alias:
		c.object(t.Obj())
		c.typ(types.Unalias(t))
	case *types.Struct:
		for f := range t.Fields() {
			c.object(f)
		}
	case *types.Interface:
		for i := range t.NumExplicitMethods() {
			c.object(t.ExplicitMethod(i))
		}
		for i := range t.NumEmbeddeds() {
			c.typ(t.EmbeddedType(i))
		}
	case *types.Pointer:
		c.typ(t.Elem())
	case *types.Slice:
		c.typ(t.Elem())
	case *types.Array:
		c.typ(t.Elem())
	case *types.Map:
		c.typ(t.Key())
		c.typ(t.Elem())
	case *types.Chan:
		c.typ(t.Elem())
	case *types.Signature:
		c.typ(t.Params())
		c.typ(t.Results())
	case *types.Tuple:
		for v := range t.Variables() {
			c.typ(v.Type())
		}
	}
}

func deprecatedFacts(pass *analysis.Pass) (hosted, native []string) {
	theirs := pass.ResultOf[upstream.Analyzer].(upstream.Result)
	ours := pass.ResultOf[deprecated.Analyzer].(*deprecated.Lookup)
	object := func(kind string, obj types.Object, text string) string {
		return fmt.Sprintf("%s %s %s at %s: %q", kind, obj.Pkg().Path(), obj, pass.Fset.Position(obj.Pos()), text)
	}
	pkgs := map[*types.Package]bool{}
	closure(pass.Pkg, pkgs)
	c := candidates{objects: map[types.Object]bool{}, types: map[types.Type]bool{}}
	for _, obj := range pass.TypesInfo.Defs {
		c.object(obj)
	}
	for pkg := range pkgs {
		for _, name := range pkg.Scope().Names() {
			c.object(pkg.Scope().Lookup(name))
		}
	}
	for obj := range c.objects {
		if obj.Pkg() == nil {
			continue
		}
		f, ok := theirs.Object(obj)
		if !ok {
			continue
		}
		hosted = append(hosted, object("listed", obj, f.Msg), object("asked", obj, f.Msg))
		if text, ok := ours.Object(obj); ok {
			native = append(native, object("asked", obj, text))
		}
	}
	for pkg := range pkgs {
		if f, ok := theirs.Package(pkg); ok {
			hosted = append(hosted, fmt.Sprintf("package %s: %q", pkg.Path(), f.Msg))
		}
		for obj, text := range ours.Objects(pkg) {
			native = append(native, object("listed", obj, text))
		}
		if text, ok := ours.Package(pkg); ok {
			native = append(native, fmt.Sprintf("package %s: %q", pkg.Path(), text))
		}
	}
	slices.Sort(hosted)
	slices.Sort(native)
	return hosted, native
}
