package build

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
)

func TestAVariantThatCarriesAnObjectFileIsLeftToGoTestC(t *testing.T) {
	b := &Batch{deps: map[string]listed{"example.com/m/dep": {listedVet: listedVet{GoFiles: []string{"dep.go"}, SysoFiles: []string{"dep_linux_amd64.syso"}}}}}
	err := b.buildVariant(t.Context(), compiler{}, Instrument{}, nil, "example.com/m/dep", importcfg{}, t.TempDir())
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}

type variantSets struct{ listed, loaded, built []string }

func variantSetsOf(t *testing.T, dir, pkg string) variantSets {
	t.Helper()
	keys := append([]string{"GOWORK", "GOMODCACHE", "GOFLAGS"}, toolEnv...)
	vals, err := goEnv(t.Context(), dir, os.Environ(), keys...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "go", "-C", dir, "list", "-test", "-deps", "-f", "{{.ImportPath}}", pkg).Output()
	if err != nil {
		t.Fatal(err)
	}
	suffix := " [" + pkg + ".test]"
	pick := func(ids []string) []string {
		var got []string
		for _, id := range ids {
			if path, ok := strings.CutSuffix(id, suffix); ok && path != pkg && path != pkg+"_test" {
				got = append(got, path)
			}
		}
		return sorted(got)
	}
	sets := variantSets{listed: pick(strings.Split(strings.TrimSpace(string(out)), "\n"))}
	cfg := load.FromGoEnv(vals, dir)
	cfg.Tests = true
	res, err := load.Load(cfg, pkg)
	if err != nil {
		t.Fatal(err)
	}
	src, err := SourceFromLoad(res, vals, cfg.Tags, dir)
	if err != nil {
		t.Fatal(err)
	}
	sets.loaded = pick(src.Graph.Order())
	nodes, err := schedulable(src.Graph, []string{pkg}, Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	b := &Batch{env: vals, deps: map[string]listed{}, sched: &schedBatch{nodes: nodes}}
	for _, n := range nodes {
		n.settle("archive of "+n.pkg.ImportPath, nil)
	}
	for _, id := range src.Graph.Order() {
		b.deps[id] = src.Graph.nodes[id].listed
	}
	n := src.Graph.nodes[pkg]
	roots, err := rootsOf(Package{ImportPath: pkg, Dir: n.Dir, GoFiles: n.GoFiles, CgoFiles: n.CgoFiles, TestGoFiles: n.TestGoFiles, XTestGoFiles: n.XTestGoFiles}, Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	cfgs, recompiled, rebuilt, err := b.importcfg(pkg, roots)
	if err != nil || recompiled {
		t.Fatalf("recompiled %v, err %v", recompiled, err)
	}
	for _, path := range rebuilt {
		if cfgs[path] != "" {
			t.Errorf("%s is rebuilt and still taken from %s", path, cfgs[path])
		}
	}
	sets.built = sorted(rebuilt)
	return sets
}

func TestTheRecompiledPackagesAreTheOnesGoListMarks(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.27\n",
		"p/p.go":       "package p\n\nimport _ \"example.com/m/base\"\n",
		"p/in_test.go": "package p\n",
		"p/x_test.go":  "package p_test\n\nimport (\n\t_ \"example.com/m/d\"\n\t_ \"example.com/m/side\"\n)\n",
		"base/b.go":    "package base\n",
		"a/a.go":       "package a\n\nimport _ \"example.com/m/p\"\n",
		"b/b.go":       "package b\n\nimport _ \"example.com/m/a\"\n",
		"c/c.go":       "package c\n\nimport (\n\t_ \"example.com/m/b\"\n\t_ \"example.com/m/side\"\n)\n",
		"d/d.go":       "package d\n\nimport (\n\t_ \"example.com/m/a\"\n\t_ \"example.com/m/c\"\n)\n",
		"side/s.go":    "package side\n\nimport _ \"example.com/m/base\"\n",
		"unused/u.go":  "package unused\n\nimport _ \"example.com/m/p\"\n",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := variantSetsOf(t, dir, "example.com/m/p")
	want := []string{"example.com/m/a", "example.com/m/b", "example.com/m/c", "example.com/m/d"}
	if !slices.Equal(got.listed, want) || !slices.Equal(got.loaded, want) || !slices.Equal(got.built, want) {
		t.Fatalf("go list marks %v\nthe loaded graph %v\nthe build recompiles %v\nwant %v", got.listed, got.loaded, got.built, want)
	}
}
