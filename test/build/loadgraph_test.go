package build_test

import (
	"encoding/json"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
)

type listedNode struct {
	ImportPath     string
	Imports        []string
	ImportMap      map[string]string
	Deps           []string
	DefaultGODEBUG string
	GoFiles        []string
	Standard       bool
}

func goListNodes(t *testing.T, dir string, environ []string, patterns []string) map[string]listedNode {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"list", "-e", "-json=ImportPath,Imports,ImportMap,Deps,DefaultGODEBUG,GoFiles,Standard", "-test", "-deps"}, patterns...)...)
	cmd.Dir, cmd.Env = dir, environ
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]listedNode{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var l listedNode
		if err := dec.Decode(&l); err != nil {
			t.Fatal(err)
		}
		nodes[l.ImportPath] = l
	}
	return nodes
}

func goEnvMap(t *testing.T, dir string, environ []string) map[string]string {
	t.Helper()
	keys := append([]string{"GOWORK", "GOMODCACHE", "GOFLAGS"}, build.ToolEnv()...)
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"env", "-json"}, keys...)...)
	cmd.Dir, cmd.Env = dir, environ
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	vals := map[string]string{}
	if err := json.Unmarshal(out, &vals); err != nil {
		t.Fatal(err)
	}
	return vals
}

func TestLoadedGraphAnswersWhatGoListAnswers(t *testing.T) {
	for _, goVersion := range []string{"1.16", "1.21", "1.27"} {
		t.Run(goVersion, func(t *testing.T) {
			environ := env(t)
			dir := setup(t, fixture{goVersion: goVersion, files: map[string]string{
				"p/p.go":        "package p\n\nimport \"net/http\"\n\nvar _ = http.StatusOK\n",
				"p/p_test.go":   "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n",
				"p/x_test.go":   "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n\t_ \"example.com/m/q\"\n)\n\nfunc TestX(t *testing.T) { _ = p.X }\n",
				"p/x.go":        "package p\n\nvar X = 1\n",
				"q/q.go":        "package q\n\nimport _ \"example.com/m/p\"\n",
				"r/r.go":        "package r\n",
				"r/r_test.go":   "package r\n\nimport \"testing\"\n\nfunc TestR(t *testing.T) {}\n",
				"r/asm_amd64.s": "",
			}})
			patterns := []string{"example.com/m/p", "example.com/m/r"}
			vals := goEnvMap(t, dir, environ)
			cfg := load.FromGoEnv(vals, dir)
			cfg.Tests = true
			res, err := load.Load(cfg, patterns...)
			if err != nil {
				t.Fatal(err)
			}
			src, err := build.SourceFromLoad(res, vals, dir)
			if err != nil {
				t.Fatal(err)
			}
			want := goListNodes(t, dir, environ, patterns)
			for _, id := range slices.Sorted(maps.Keys(want)) {
				w := want[id]
				n, ok := src.Graph.Node(id)
				if !ok {
					t.Errorf("%s is missing from the loaded graph", id)
					continue
				}
				if !slices.Equal(n.Imports, w.Imports) {
					t.Errorf("%s: imports\n got %v\nwant %v", id, n.Imports, w.Imports)
				}
				if got := src.Graph.Deps(id); !slices.Equal(got, slices.Sorted(slices.Values(w.Deps))) {
					t.Errorf("%s: deps\n got %v\nwant %v", id, got, w.Deps)
				}
				if !maps.Equal(n.ImportMap, w.ImportMap) && len(n.ImportMap)+len(w.ImportMap) > 0 {
					t.Errorf("%s: import map\n got %v\nwant %v", id, n.ImportMap, w.ImportMap)
				}
				if n.DefaultGODEBUG != w.DefaultGODEBUG {
					t.Errorf("%s: default godebug %q, want %q", id, n.DefaultGODEBUG, w.DefaultGODEBUG)
				}
			}
			if len(src.Graph.Order()) != len(want) {
				t.Errorf("loaded graph has %d packages, go list has %d", len(src.Graph.Order()), len(want))
			}
		})
	}
}
