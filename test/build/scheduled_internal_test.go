package build

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTheScheduledClosureCompilesOnlyWhatTheTestBinaryLinks(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.27\n",
		"p/p.go":      "package p\n\nimport _ \"example.com/m/q\"\n",
		"p/p_test.go": "package p\n\nimport (\n\t\"testing\"\n\n\t_ \"example.com/m/r\"\n)\n\nfunc TestA(t *testing.T) {}\n",
		"q/q.go":      "package q\n",
		"r/r.go":      "package r\n",
		"s/s.go":      "package s\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	g, err := LoadGraph(t.Context(), dir, os.Environ(), nil, []string{"example.com/m/p"})
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := schedulable(g, []string{"example.com/m/p"}, Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/m/q", "example.com/m/r", "testing", "runtime", "unsafe"} {
		if _, ok := nodes[want]; !ok {
			t.Errorf("%s is missing from the closure", want)
		}
	}
	for _, not := range []string{"example.com/m/p", "example.com/m/s", "example.com/m/p_test"} {
		if _, ok := nodes[not]; ok {
			t.Errorf("%s is in the closure, the test binary does not link its plain archive", not)
		}
	}
	if !slices.Contains(g.Order(), "example.com/m/p [example.com/m/p.test]") {
		t.Errorf("the graph misses the test variant: %v", g.Order())
	}
}

func TestScheduledBlockerAllowsCoverOnlyWithALoadedGraph(t *testing.T) {
	in := Instrument{Cover: &Cover{Mode: "set", Patterns: []string{"./..."}, Selected: []string{"p"}}}
	if got := scheduledBlocker(in, nil, false); got == "" {
		t.Fatal("coverage without a loaded graph must stay blocked")
	}
	if got := scheduledBlocker(in, nil, true); got != "" {
		t.Fatalf("coverage with a loaded graph must schedule, blocked by %q", got)
	}
}

func TestCoverSelectsOnlyListedPackagesWhenPatternsAreGiven(t *testing.T) {
	c := &Cover{Mode: "set", Patterns: []string{"./..."}, Selected: []string{"a", "b"}}
	if !c.selects("a") || c.selects("c") {
		t.Fatal("selects must follow Selected")
	}
	if (&Cover{Mode: "set"}).selects("a") {
		t.Fatal("no patterns means only the tested package is covered, never a dependency")
	}
}
