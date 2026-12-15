package build

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
)

func walked(pkgs []*load.Package) map[string][]string {
	direct := map[string][]string{}
	for _, p := range pkgs {
		for _, imp := range p.Imports {
			if imp != "C" {
				direct[p.ImportPath] = append(direct[p.ImportPath], imp)
			}
		}
		for _, q := range p.Imported {
			direct[p.ImportPath] = append(direct[p.ImportPath], q.ImportPath)
		}
	}
	out := map[string][]string{}
	for _, p := range pkgs {
		seen := map[string]bool{}
		var all []string
		todo := slices.Clone(direct[p.ImportPath])
		for len(todo) > 0 {
			id := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if !seen[id] {
				seen[id] = true
				all = append(all, id)
				todo = append(todo, direct[id]...)
			}
		}
		slices.Sort(all)
		out[p.ImportPath] = all
	}
	return out
}

func sameClosures(t *testing.T, pkgs []*load.Package) {
	t.Helper()
	want, got := walked(pkgs), newClosures(pkgs)
	for _, p := range pkgs {
		if deps := got.add(p.ImportPath, p.Imports, p.Imported); !slices.Equal(deps, want[p.ImportPath]) {
			t.Errorf("%s: got %d packages %.300v, want %d %.300v", p.ImportPath, len(deps), deps, len(want[p.ImportPath]), want[p.ImportPath])
		}
	}
}

func TestClosuresHoldEveryPackageAWalkFindsInTheSameOrder(t *testing.T) {
	if module := os.Getenv("VXTEST_GRAPH_MODULE"); module != "" {
		vals, err := goEnv(t.Context(), module, os.Environ(), append([]string{"GOWORK", "GOMODCACHE", "GOFLAGS"}, toolEnv...)...)
		if err != nil {
			t.Fatal(err)
		}
		cfg := load.FromGoEnv(vals, module)
		cfg.Tests = true
		res, err := load.Load(cfg, "./...")
		if err != nil {
			t.Fatal(err)
		}
		sameClosures(t, res.Packages)
		t.Logf("%d packages compared in %s", len(res.Packages), module)
		return
	}
	var pkgs []*load.Package
	for i := range 200 {
		p := &load.Package{ImportPath: fmt.Sprintf("m/p%d", (i*73)%200), Imports: []string{"C"}}
		for _, back := range []int{1, 2, 63, 64, 65, 130} {
			if i >= back && i%(back%7+2) == 0 {
				p.Imports = append(p.Imports, pkgs[i-back].ImportPath)
			}
		}
		if i > 10 && i%5 == 0 {
			p.Imported = append(p.Imported, pkgs[i-10])
		}
		if i%9 == 0 {
			p.ImportPath += " [m/t.test]"
		}
		pkgs = append(pkgs, p)
	}
	sameClosures(t, pkgs)
}
