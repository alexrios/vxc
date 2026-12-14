package revive

import (
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestStdImportsIncludeUnlistedGOROOTPackages(t *testing.T) {
	pkg := types.NewPackage("runtime", "runtime")
	for _, path := range []string{"internal/abi", "runtime/race", "time/tzdata", "vendor/golang.org/x/net/dns/dnsmessage"} {
		imp := types.NewPackage(path, "dep")
		pkg.SetImports([]*types.Package{imp})
		imports := stdImports(&analysis.Pass{Pkg: pkg})
		if imports[path] != imp {
			t.Errorf("missing %s", path)
		}
		if path == "vendor/golang.org/x/net/dns/dnsmessage" && imports["golang.org/x/net/dns/dnsmessage"] != imp {
			t.Error("missing source import path for vendored package")
		}
	}
}

func TestStdImportsUseRegularExportsForExternalTests(t *testing.T) {
	fset := token.NewFileSet()
	pkg := types.NewPackage("math/rand", "rand")
	for name, filename := range map[string]string{"Read": "rand.go", "Helper": "export_test.go"} {
		file := fset.AddFile(filename, -1, 10)
		pkg.Scope().Insert(types.NewVar(file.Pos(1), pkg, name, types.Typ[types.Int]))
	}
	test := types.NewPackage("math/rand_test", "rand_test")
	test.SetImports([]*types.Package{pkg})
	got := stdImports(&analysis.Pass{Pkg: test, Fset: fset})[pkg.Path()]
	if got == nil || got.Scope().Lookup("Read") == nil || got.Scope().Lookup("Helper") != nil || pkg.Scope().Lookup("Helper") == nil {
		t.Fatalf("expected only regular exports, got %v", got)
	}
}

func TestStdImportsExcludeModulePackages(t *testing.T) {
	pkg := types.NewPackage("local/p", "p")
	pkg.SetImports([]*types.Package{types.NewPackage("local/sub", "sub"), types.NewPackage("example.org/dep", "dep")})
	imports := stdImports(&analysis.Pass{Pkg: pkg, Module: &analysis.Module{Path: "local"}})
	if len(imports) != 1 || imports["unsafe"] != types.Unsafe {
		t.Fatalf("unexpected imports %v", imports)
	}
}
