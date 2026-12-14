package revive

import (
	"go/types"
	"testing"
)

func TestPassImporterResolvesOnlyStandardLibraryImports(t *testing.T) {
	std := types.NewPackage("time", "time")
	dep := types.NewPackage("example.com/dep", "dep")
	own := types.NewPackage("example.com/own", "own")
	own.SetImports([]*types.Package{std, dep})
	imp := passImporter{pkg: own}
	if got, err := imp.Import("time"); err != nil || got != std {
		t.Fatalf("standard-library import not resolved: %v %v", got, err)
	}
	if _, err := imp.Import("example.com/dep"); err == nil {
		t.Fatal("module import resolved; revive's own importer cannot, and golangci-lint stays silent on it")
	}
}

func TestPassImporterKeepsTheAnalyzedModulesOwnPathsUnresolved(t *testing.T) {
	sub := types.NewPackage("local/sub", "sub")
	own := types.NewPackage("local/own", "own")
	own.SetImports([]*types.Package{sub})
	if _, err := (passImporter{pkg: own}).Import("local/sub"); err == nil {
		t.Fatal("a dotless path under the analyzed package's own root resolved as standard library")
	}
}

func TestPassImporterSharesGOROOTTypesWithinOneRoot(t *testing.T) {
	inner := types.NewPackage("crypto/internal/rand", "rand")
	outer := types.NewPackage("crypto/rand", "rand")
	outer.SetImports([]*types.Package{inner})
	imp := passImporter{pkg: outer, standard: true}
	if got, err := imp.Import(inner.Path()); err != nil || got != inner {
		t.Fatalf("expected the pass package, got %v, %v", got, err)
	}
}
