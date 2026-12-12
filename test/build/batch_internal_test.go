package build

import (
	"maps"
	"testing"
)

func goBuilt() map[string]listed {
	return map[string]listed{
		"fmt":                                    {ImportPath: "fmt", Export: "/c/fmt"},
		"unsafe":                                 {ImportPath: "unsafe"},
		"example.com/m/p":                        {ImportPath: "example.com/m/p", Export: "/c/p"},
		"example.com/m/p [example.com/m/p.test]": {ImportPath: "example.com/m/p [example.com/m/p.test]", Export: "/c/pv"},
		"example.com/m/q [example.com/m/p.test]": {ImportPath: "example.com/m/q [example.com/m/p.test]", Export: "/c/qv"},
		"example.com/m/p.test":                   {ImportPath: "example.com/m/p.test", Export: "/c/main", GoFiles: []string{"/c/main.go"}, Deps: []string{"fmt", "unsafe", "example.com/m/p [example.com/m/p.test]", "example.com/m/q [example.com/m/p.test]"}},
	}
}

func batchOf(deps map[string]listed) *Batch {
	return &Batch{deps: deps, tests: func() (map[string]listed, error) { return deps, nil }}
}

func TestTheTestMainSourceGoGeneratedIsCompiledWithTheArchivesGoLinksItWith(t *testing.T) {
	main, cfg, ok := batchOf(goBuilt()).goTestMain("example.com/m/p", Instrument{})
	if !ok || main != "/c/main.go" {
		t.Fatalf("got %q, %v", main, ok)
	}
	want := importcfg{"fmt": "/c/fmt", "example.com/m/p": "/c/pv", "example.com/m/q": "/c/qv"}
	if !maps.Equal(cfg, want) {
		t.Fatalf("got %v, want %v", cfg, want)
	}
}

func TestTheTestMainSourceGoGeneratedIsNotUsedWhenAnythingItNeedsDidNotBuild(t *testing.T) {
	for name, tc := range map[string]struct {
		in     Instrument
		change func(map[string]listed)
	}{
		"coverage":            {Instrument{Cover: &Cover{}}, func(map[string]listed) {}},
		"fuzzing":             {Instrument{Fuzz: true}, func(map[string]listed) {}},
		"no test main listed": {Instrument{}, func(d map[string]listed) { delete(d, "example.com/m/p.test") }},
		"a test main in error": {Instrument{}, func(d map[string]listed) {
			l := d["example.com/m/p.test"]
			l.Error = &struct{ Err string }{"x"}
			d["example.com/m/p.test"] = l
		}},
		"no test main source": {Instrument{}, func(d map[string]listed) {
			l := d["example.com/m/p.test"]
			l.GoFiles = nil
			d["example.com/m/p.test"] = l
		}},
		"a relative test main source": {Instrument{}, func(d map[string]listed) {
			l := d["example.com/m/p.test"]
			l.GoFiles = []string{"m.go"}
			d["example.com/m/p.test"] = l
		}},
		"a dependency in error":           {Instrument{}, func(d map[string]listed) { l := d["fmt"]; l.Error = &struct{ Err string }{"x"}; d["fmt"] = l }},
		"a dependency without an archive": {Instrument{}, func(d map[string]listed) { l := d["fmt"]; l.Export = ""; d["fmt"] = l }},
		"a dependency not listed":         {Instrument{}, func(d map[string]listed) { delete(d, "fmt") }},
		"a vendored dependency": {Instrument{}, func(d map[string]listed) {
			d["example.com/m/vendor/v"] = listed{ImportPath: "example.com/m/vendor/v", Export: "/c/v"}
			l := d["example.com/m/p.test"]
			l.Deps = append(l.Deps, "example.com/m/vendor/v")
			d["example.com/m/p.test"] = l
		}},
		"two archives for one path": {Instrument{}, func(d map[string]listed) {
			l := d["example.com/m/p.test"]
			l.Deps = append(l.Deps, "example.com/m/p")
			d["example.com/m/p.test"] = l
		}},
	} {
		deps := goBuilt()
		tc.change(deps)
		if main, cfg, ok := batchOf(deps).goTestMain("example.com/m/p", tc.in); ok {
			t.Errorf("%s: got %q and %v, want the test main compiled natively", name, main, cfg)
		}
	}
}

func TestABatchWithoutAListOfTestsFallsBackWithoutPanicking(t *testing.T) {
	b := &Batch{env: map[string]string{}, deps: map[string]listed{}}
	if source, cfg, ok := b.goTestMain("example.com/m/p", Instrument{}); ok || source != "" || cfg != nil {
		t.Fatalf("got %q and %v, want the native test main", source, cfg)
	}
}
