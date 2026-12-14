package oracletest

import (
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis"
)

type spaceFact struct{ N int }

func (*spaceFact) AFact() {}

func TestFactSpacesAreIndependent(t *testing.T) {
	hosted, native := newFactSpace(), newFactSpace()
	pkg := types.NewPackage("example.com/a", "a")
	exporter := &analysis.Pass{Pkg: pkg}
	hosted.install(exporter)
	exporter.ExportPackageFact(&spaceFact{N: 1})

	importer := &analysis.Pass{Pkg: types.NewPackage("example.com/b", "b")}
	native.install(importer)
	if importer.ImportPackageFact(pkg, new(spaceFact)) {
		t.Fatal("the native space saw a fact exported into the hosted one")
	}
	hosted.install(importer)
	got := new(spaceFact)
	if !importer.ImportPackageFact(pkg, got) || got.N != 1 {
		t.Fatalf("the hosted space lost its own fact: %+v", got)
	}
}

func TestFactSpaceSeparatesPackageVariants(t *testing.T) {
	space := newFactSpace()
	variant := func() (*analysis.Pass, types.Object) {
		pkg := types.NewPackage("example.com/a", "a")
		obj := types.NewVar(0, pkg, "Exported", types.Typ[types.Int])
		pkg.Scope().Insert(obj)
		pass := &analysis.Pass{Pkg: pkg}
		space.install(pass)
		return pass, obj
	}
	base, obj := variant()
	base.ExportObjectFact(obj, &spaceFact{N: 1})
	base.ExportPackageFact(&spaceFact{N: 1})
	test, testObj := variant()
	if test.ImportObjectFact(testObj, new(spaceFact)) || test.ImportPackageFact(test.Pkg, new(spaceFact)) {
		t.Fatal("test variant imported facts from the base package as its own")
	}
	test.ExportObjectFact(testObj, &spaceFact{N: 2})
	test.ExportPackageFact(&spaceFact{N: 2})
	objs, pkgs := space.of(base.Pkg)
	if len(objs) != 1 || objs[0].Object != obj || objs[0].Fact.(*spaceFact).N != 1 ||
		len(pkgs) != 1 || pkgs[0].Fact.(*spaceFact).N != 1 {
		t.Fatalf("test variant replaced base facts: %v, %v", objs, pkgs)
	}
	importer := &analysis.Pass{Pkg: types.NewPackage("example.com/b", "b")}
	space.install(importer)
	got := new(spaceFact)
	if !importer.ImportObjectFact(obj, got) || got.N != 1 || !importer.ImportPackageFact(test.Pkg, got) || got.N != 2 {
		t.Fatal("importer did not see the facts for the requested variants")
	}
}

func TestFactSpaceResolvesSeparatelyLoadedImports(t *testing.T) {
	space := newFactSpace()
	pkg := types.NewPackage("example.com/a", "a")
	obj := types.NewVar(0, pkg, "Exported", types.Typ[types.Int])
	pkg.Scope().Insert(obj)
	exporter := &analysis.Pass{Pkg: pkg}
	space.install(exporter)
	exporter.ExportObjectFact(obj, &spaceFact{N: 1})
	exporter.ExportPackageFact(&spaceFact{N: 2})

	importer := &analysis.Pass{Pkg: types.NewPackage("example.com/b", "b")}
	space.install(importer)
	dep := types.NewPackage(pkg.Path(), pkg.Name())
	imported := types.NewVar(0, dep, obj.Name(), obj.Type())
	dep.Scope().Insert(imported)
	got := new(spaceFact)
	if !importer.ImportObjectFact(imported, got) || got.N != 1 || !importer.ImportPackageFact(dep, got) || got.N != 2 {
		t.Fatal("importer lost facts when the dependency was loaded separately")
	}
}
