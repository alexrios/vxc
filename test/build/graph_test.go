package build_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/build"
)

func TestGraphDepsEqualTheExportListingWithoutBuildingAnything(t *testing.T) {
	environ := env(t)
	tool := filepath.Join(t.TempDir(), "toolexec.sh")
	ran := filepath.Join(t.TempDir(), "ran")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\necho \"$1\" >> "+ran+"\nexec \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := setup(t, fixture{goVersion: "1.27", files: map[string]string{
		"p/p.go":      "package p\n",
		"q/q.go":      "package q\n\nimport _ \"example.com/m/p\"\n",
		"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t_ \"example.com/m/q\"\n)\n\nfunc TestQ(t *testing.T) {}\n",
		"r/r.go":      "package r\n\nimport \"net/http\"\n\nvar _ = http.StatusOK\n",
		"r/r_test.go": "package r\n\nimport \"testing\"\n\nfunc TestR(t *testing.T) {}\n",
	}})
	patterns := []string{"example.com/m/p", "example.com/m/r"}
	g, err := build.LoadGraph(t.Context(), dir, environ, []string{"-toolexec=" + tool}, patterns)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ran); len(b) > 0 {
		t.Fatalf("loading the graph ran build tools:\n%s", b)
	}
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"list", "-e", "-json=ImportPath,Deps", "-test", "-export", "-deps"}, patterns...)...)
	cmd.Dir, cmd.Env = dir, environ
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	seen := 0
	for dec.More() {
		var l struct {
			ImportPath string
			Deps       []string
		}
		if err := dec.Decode(&l); err != nil {
			t.Fatal(err)
		}
		seen++
		if _, ok := g.Node(l.ImportPath); !ok {
			t.Errorf("%s is missing from the graph", l.ImportPath)
			continue
		}
		want := slices.Sorted(slices.Values(l.Deps))
		if got := g.Deps(l.ImportPath); !slices.Equal(got, want) {
			t.Errorf("%s: deps\n got %v\nwant %v", l.ImportPath, got, want)
		}
	}
	if len(g.Order()) != seen {
		t.Errorf("graph has %d packages, go list -export has %d", len(g.Order()), seen)
	}
}

func TestGraphOrderPutsEveryImportFirst(t *testing.T) {
	environ := env(t)
	dir := setup(t, fixture{goVersion: "1.27", files: map[string]string{
		"p/p.go":      "package p\n\nimport \"strings\"\n\nvar _ = strings.ToUpper\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n",
	}})
	g, err := build.LoadGraph(t.Context(), dir, environ, nil, []string{"example.com/m/p"})
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]int{}
	for i, id := range g.Order() {
		at[id] = i
	}
	for _, id := range g.Order() {
		for _, dep := range g.Deps(id) {
			if j, ok := at[dep]; !ok || j >= at[id] {
				t.Errorf("%s is listed before its dependency %s", id, dep)
			}
		}
	}
}
