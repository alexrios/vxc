package build

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func chainBatch(n int) (*Batch, []string) {
	deps := map[string]listed{}
	var names []string
	for i := range n {
		name := fmt.Sprintf("example.com/c%04d", i)
		l := listed{ImportPath: name, Export: "/c/" + name, Deps: slices.Clone(names)}
		l.Module = json.RawMessage(fmt.Sprintf(`{"Path":"example.com/m%d","Version":"v1.0.0","Sum":"h1:x"}`, i%4))
		deps[name], names = l, append(names, name)
	}
	return batchOf(deps), names
}

func TestABinaryThatNothingBelowImportsBackIsFoundWithOneSearchPerImport(t *testing.T) {
	defer func(real func([]string, string) bool) { depsContain = real }(depsContain)
	searches := 0
	depsContain = func(deps []string, pkg string) bool { searches++; return slices.Contains(deps, pkg) }
	b, names := chainBatch(200)
	b.deps["example.com/p"] = listed{ImportPath: "example.com/p"}
	roots := names[190:]
	cfg, recompiled, rebuilt, err := b.importcfg("example.com/p", roots)
	if err != nil || recompiled || len(rebuilt) != 0 || len(cfg) != 200 {
		t.Fatalf("%d archives, recompiled %v, rebuilt %v, err %v", len(cfg), recompiled, rebuilt, err)
	}
	if searches > len(roots) {
		t.Fatalf("%d searches through import closures for %d imports and %d packages", searches, len(roots), len(cfg))
	}
}

func TestTheImportersOfTheTestedPackageAreFoundBelowAnyImport(t *testing.T) {
	b, names := chainBatch(20)
	tested := names[7]
	_, _, rebuilt, err := b.importcfg(tested, []string{names[3], names[12], names[18]})
	if err != nil {
		t.Fatal(err)
	}
	if want := names[8:19]; !slices.Equal(sorted(rebuilt), want) {
		t.Fatalf("rebuilt %v, want %v", rebuilt, want)
	}
}

func TestTheModulesOfABinaryAreDecodedOnce(t *testing.T) {
	infos := map[int]string{}
	cost := map[int]float64{}
	for _, n := range []int{100, 400} {
		b, names := chainBatch(n)
		b.env = map[string]string{}
		b.deps["example.com/p"] = listed{ImportPath: "example.com/p"}
		cfg := importcfg{}
		for _, name := range names {
			cfg[name] = "/c/" + name
		}
		cost[n] = testing.AllocsPerRun(5, func() {
			info, err := b.modinfo(Package{ImportPath: "example.com/p"}, Instrument{PGO: "off"}, cfg, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			infos[n] = info
		})
	}
	if infos[100] != infos[400] {
		t.Fatalf("the same four modules give %q and %q", infos[100], infos[400])
	}
	if perPackage := (cost[400] - cost[100]) / 300; perPackage > 1.5 {
		t.Fatalf("%.1f allocations for each more package of a known module, want the lookup alone", perPackage)
	}
}

func TestAModuleThatCannotBeReadIsAnErrorEachTime(t *testing.T) {
	var c moduleMemo
	for range 2 {
		if _, _, err := c.of(json.RawMessage(`{"Path":1}`)); err == nil {
			t.Fatal("no error")
		}
		if m, ok, err := c.of(nil); m != nil || ok || err != nil {
			t.Fatalf("no module gives %v, %v, %v", m, ok, err)
		}
	}
}
