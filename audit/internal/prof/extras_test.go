package prof

import (
	"slices"
	"strings"
	"testing"
)

func TestLabeledExtrasPlumbing(t *testing.T) {
	saved := labeledExtras
	t.Cleanup(func() { labeledExtras = saved })
	labeledExtras = nil
	var runs []int
	var sawTest, sawMarker, sawShared bool
	labeledExtras = []labeledExtra{{
		Name:    "fake",
		Enabled: func(Options) bool { return true },
		Helper: func(pkgName string) []byte {
			return []byte("package " + pkgName + "\n\nfunc init() { vxprofEnd = append(vxprofEnd, func(name string) { println(\"vxprof-fake \" + name) }) }\n")
		},
		Args: func(o Options, dir string, run int) []string { return []string{"-test.shuffle=off"} },
		Collect: func(c *labeledCollect) error {
			runs = append(runs, c.Run)
			sawTest = sawTest || c.Tests["TestSlow"] != nil
			sawShared = sawShared || c.Tests[sharedName] != nil
			sawMarker = sawMarker || strings.Contains(c.Output, "vxprof-fake TestSlow")
			return nil
		},
	}}
	o := Options{Root: fixtureRoot(t), Patterns: []string{"."}, Jobs: 1, Runs: 2}.withDefaults()
	pkgs, err := testedPackages(t.Context(), o)
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %d, err = %v", len(pkgs), err)
	}
	if _, _, err := labeledPackage(t.Context(), o, pkgs[0], t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(runs, []int{0, 1}) || !sawTest || !sawMarker || !sawShared {
		t.Fatalf("collect runs = %v, saw TestSlow = %t, saw helper marker = %t, saw shared = %t", runs, sawTest, sawMarker, sawShared)
	}
}

func TestExtrasAreInactiveWhenDisabled(t *testing.T) {
	for _, x := range activeExtras(Options{NoAlloc: true}) {
		t.Errorf("extra %q active with no flags", x.Name)
	}
	names := map[string]bool{}
	for _, x := range activeExtras(Options{Block: true}) {
		names[x.Name] = true
	}
	if !names["block"] || !names["allocx"] || len(names) != 2 {
		t.Fatalf("active with -block = %v, want block and allocx", names)
	}
}

func TestLabeledRunsAreQuietUnlessTheCounterNeedsVerboseOutput(t *testing.T) {
	saved := labeledExtras
	t.Cleanup(func() { labeledExtras = saved })
	for _, fast := range []bool{false, true} {
		var verbose bool
		labeledExtras = []labeledExtra{{
			Name:    "spy",
			Enabled: func(Options) bool { return true },
			Helper:  func(pkgName string) []byte { return []byte("package " + pkgName + "\n") },
			Collect: func(c *labeledCollect) error {
				verbose = verbose || strings.Contains(c.Output, "=== RUN")
				return nil
			},
		}}
		o := Options{Root: fixtureRoot(t), Patterns: []string{"."}, Jobs: 1, Runs: 1, NoAlloc: true, AllocFast: fast}.withDefaults()
		pkgs, err := testedPackages(t.Context(), o)
		if err != nil || len(pkgs) != 1 {
			t.Fatalf("packages = %d, err = %v", len(pkgs), err)
		}
		if _, _, err := labeledPackage(t.Context(), o, pkgs[0], t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if verbose != fast {
			t.Errorf("AllocFast=%t: verbose output = %t; chatty test output makes the testing package contend on its own mutex and pollutes mutex profiles", fast, verbose)
		}
	}
}
