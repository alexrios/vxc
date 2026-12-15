package app

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
)

func importChain(n int) []*load.Package {
	all := make([]*load.Package, n)
	for i := range all {
		all[i] = &load.Package{ImportPath: fmt.Sprintf("m/p%03d", i), Imported: slices.Clone(all[max(0, i-2):i])}
	}
	return all
}

func TestALoadWithoutErrorsIsNotWalkedForEachPackage(t *testing.T) {
	ld := loaded{sound: true}
	for _, n := range []int{50, 800} {
		all := importChain(n)
		if allocs := testing.AllocsPerRun(5, func() { printOrder(ld, all) }); allocs > 20 {
			t.Errorf("%d packages without an error take %.0f allocations, want the order alone and no set of visited packages", n, allocs)
		}
	}
}

func TestALoadWithAnErrorStillPrintsWhatDependsOnItFirst(t *testing.T) {
	all := importChain(6)
	all[3].Err = errors.New("broken")
	if got, want := printOrder(loaded{}, all), []int{3, 4, 5, 0, 1, 2}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

func TestOnlyALoadInWhichEveryPackageLoadedIsSound(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	for name, want := range map[string]bool{"fmt": true, "example.com/not/there": false} {
		dir := suite(t, map[string]string{"go.mod": "module example.com/m\n\ngo 1.27\n", "a/a.go": "package a\n", "b/b.go": "package b\n\nimport _ \"" + name + "\"\n"})
		ld, err := loadPackages(t.Context(), dir, options{patterns: []string{"./..."}})
		if err != nil {
			t.Fatal(err)
		}
		if ld.sound != want {
			t.Errorf("importing %s: sound %v, want %v", name, ld.sound, want)
		}
		for _, p := range ld.universe {
			if (ld.failure(p) == nil) != (loadFailure(p) == nil) {
				t.Errorf("importing %s: %s has another failure than a walk finds", name, p.ImportPath)
			}
		}
	}
}
