package build_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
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
			src, err := build.SourceFromLoad(res, vals, cfg.Tags, dir)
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

func TestLoadedGraphRefusesOnlyARealGodebugDirective(t *testing.T) {
	cases := []struct {
		name, mod, work, refused string
	}{
		{name: "a required module named godebug", mod: "require github.com/kylelemons/godebug v1.1.0 // indirect\n"},
		{name: "a required module named godebug in a block", mod: "require (\n\tgithub.com/kylelemons/godebug v1.1.0 // indirect\n)\n"},
		{name: "comments", mod: "// godebug http2client=0\n// godebug (\n// )\n"},
		{name: "a directive", mod: "godebug http2client=0\n", refused: "go.mod godebug"},
		{name: "a directive after tabs", mod: "\tgodebug\thttp2client=0 // why\n", refused: "go.mod godebug"},
		{name: "a block", mod: "godebug (\n\t// why\n\thttp2client=0\n)\n", refused: "go.mod godebug"},
		{name: "a default", mod: "godebug default=go1.21\n", refused: "go.mod godebug"},
		{name: "a directive next to a required module", mod: "require github.com/kylelemons/godebug v1.1.0 // indirect\n\ngodebug http2client=0\n", refused: "go.mod godebug"},
		{name: "a directive of go.work", work: "go 1.27\n\nuse .\n\ngodebug http2client=0\n", refused: "go.work"},
		{name: "a block of go.work", work: "go 1.27\n\nuse .\n\ngodebug (\n\thttp2client=0\n)\n", refused: "go.work"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env(t)
			dir := setup(t, fixture{goVersion: "1.21", files: map[string]string{
				"go.mod":      "module example.com/m\n\ngo 1.21\n\nreplace github.com/kylelemons/godebug => ./dep\n\n" + tc.mod,
				"dep/go.mod":  "module github.com/kylelemons/godebug\n\ngo 1.21\n",
				"p/p.go":      "package p\n",
				"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n",
			}})
			if tc.work != "" {
				work := filepath.Join(dir, "go.work")
				if err := os.WriteFile(work, []byte(tc.work), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GOWORK", work)
			}
			environ := os.Environ()
			vals := goEnvMap(t, dir, environ)
			cfg := load.FromGoEnv(vals, dir)
			cfg.Tests = true
			res, err := load.Load(cfg, "example.com/m/p")
			if err != nil {
				t.Fatal(err)
			}
			src, err := build.SourceFromLoad(res, vals, cfg.Tags, dir)
			if tc.refused != "" {
				if !errors.Is(err, build.ErrUnsupported) || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("got %v, want ErrUnsupported naming %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := goListNodes(t, dir, environ, []string{"example.com/m/p"})["example.com/m/p.test"].DefaultGODEBUG
			if n, ok := src.Graph.Node("example.com/m/p.test"); !ok || n.DefaultGODEBUG != want || want == "" {
				t.Fatalf("default godebug %+v, want %q", n, want)
			}
		})
	}
}
