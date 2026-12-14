package selection_test

import (
	"go/build"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/selection"
)

var fixture = map[string]string{
	"go.mod":                    "module example.com/m\n\ngo 1.22\n",
	"m.go":                      "package m\n",
	"README.md":                 "m\n",
	"a/a.go":                    "package a\n",
	"a/a_test.go":               "package a\n",
	"b/b.go":                    "package b\n\nimport _ \"example.com/m/a\"\n",
	"b/_fixtures/y.json":        "{}\n",
	"c/c.go":                    "package c\n\nimport _ \"example.com/m/b\"\n",
	"c/c_test.go":               "package c\n",
	"c/config.yaml":             "x: 1\n",
	"d/d.go":                    "package d\n",
	"d/d_test.go":               "package d\n\nimport _ \"example.com/m/a\"\n",
	"e/e.go":                    "package e\n",
	"e/x_test.go":               "package e_test\n\nimport (\n\t_ \"example.com/m/e\"\n\t_ \"example.com/m/f\"\n)\n",
	"f/f.go":                    "package f\n\nimport _ \"example.com/m/e\"\n",
	"g/g.go":                    "package g\n\nimport \"embed\"\n\n//go:embed data/*.txt\nvar Data embed.FS\n",
	"g/data/x.txt":              "x\n",
	"g/g_test.go":               "package g\n",
	"h/h.go":                    "package h\n",
	"h/h_test.go":               "package h\n",
	"h/testdata/in.json":        "{}\n",
	"k/k.go":                    "package k\n\nimport _ \"example.com/m/h\"\n",
	"k/k_test.go":               "package k\n",
	"t/t.go":                    "package t\n",
	"t/t_windows.go":            "package t\n",
	"t/t_test.go":               "package t\n",
	"t/tagged_test.go":          "//go:build integration\n\npackage t\n",
	"cg/cg.go":                  "package cg\n\nimport \"C\"\n",
	"cg/x.c":                    "int x;\n",
	"cg/cg_test.go":             "package cg\n",
	"cmd/srv/main.go":           "package main\n\nimport _ \"example.com/m/a\"\n\nfunc main() {}\n",
	"e2e/e2e.go":                "package e2e\n\nimport _ \"os/exec\"\n",
	"e2e/e2e_test.go":           "package e2e\n",
	"p/p.go":                    "package p\n\nimport _ \"embed\"\n\n//go:embed q/data.txt\nvar D string\n",
	"p/q/q.go":                  "package q\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar D string\n",
	"p/q/data.txt":              "x\n",
	"r/r.go":                    "package r\n\nimport _ \"embed\"\n\n//go:embed README.md\nvar D string\n",
	"r/README.md":               "r\n",
	"c/.snapshots/x.txt":        "x\n",
	"docs/static/page.html":     "x\n",
	"assets.go":                 "package m\n\nimport _ \"embed\"\n\n//go:embed docs/static/page.html\nvar Page string\n",
	"docs/guide.md":             "guide\n",
	".github/workflows/ci.yml":  "on: push\n",
	"testdata/shared/case.json": "{}\n",
	"sub/go.mod":                "module example.com/sub\n\ngo 1.22\n",
	"sub/s.go":                  "package s\n",
}

func setup(t *testing.T) (string, []*load.Package, []*load.Package) {
	t.Helper()
	root := t.TempDir()
	for name, body := range fixture {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := load.Load(load.Config{
		Dir: root, GOROOT: build.Default.GOROOT, GOMODCACHE: t.TempDir(), GOOS: "linux", GOARCH: runtime.GOARCH,
		GOWORK: "off", Mod: "mod", Tests: true, CgoEnabled: true, Workers: 2,
	}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var universe []*load.Package
	for _, p := range res.Roots {
		if p.ForTest == "" && !strings.HasSuffix(p.ImportPath, ".test") {
			universe = append(universe, p)
		}
	}
	return root, res.Packages, universe
}

func TestSelectByTriggerClass(t *testing.T) {
	root, pkgs, universe := setup(t)
	all := []string{"*"}
	cases := []struct {
		name       string
		changed    []string
		deleted    []string
		ignore     []string
		outsideAll bool
		inputs     map[string][]string
		bumps      []string
		unrecorded []string
		want       []string
		class      selection.Class
	}{
		{name: "library change reaches importers, test-only importers, mains and exec consumers", changed: []string{"a/a.go"}, want: []string{"a", "b", "c", "cmd/srv", "d", "e2e"}, class: selection.Go},
		{name: "test file selects only its package", changed: []string{"a/a_test.go"}, want: []string{"a"}, class: selection.Test},
		{name: "external test package import selects the importer", changed: []string{"f/f.go"}, want: []string{"e", "f"}, class: selection.Go},
		{name: "cycle through an external test", changed: []string{"e/e.go"}, want: []string{"e", "f"}, class: selection.Go},
		{name: "embedded file selects the embedding package", changed: []string{"g/data/x.txt"}, want: []string{"g"}, class: selection.Embed},
		{name: "testdata selects its package and dependents", changed: []string{"h/testdata/in.json"}, want: []string{"h", "k"}, class: selection.Testdata},
		{name: "underscore directory counts as test data", changed: []string{"b/_fixtures/y.json"}, want: []string{"b", "c"}, class: selection.Testdata},
		{name: "file excluded by build constraints still selects its package", changed: []string{"t/t_windows.go"}, want: []string{"t"}, class: selection.Constraint},
		{name: "tagged test file", changed: []string{"t/tagged_test.go"}, want: []string{"t"}, class: selection.Test},
		{name: "C source selects the cgo packages", changed: []string{"cg/x.c"}, want: []string{"cg"}, class: selection.Cgo},
		{name: "non-Go file in a package directory", changed: []string{"c/config.yaml"}, want: []string{"c"}, class: selection.Data},
		{name: "exec helper outside every main closure", changed: []string{"e2e/e2e.go"}, want: []string{"e2e"}, class: selection.Go},
		{name: "deleted file of a live package", deleted: []string{"a/gone.go"}, want: []string{"a", "b", "c", "cmd/srv", "d", "e2e"}, class: selection.Go},
		{name: "rename is a deletion and an addition", changed: []string{"h/h.go"}, deleted: []string{"h/old.go"}, want: []string{"h", "k"}, class: selection.Go},
		{name: "go.mod selects all", changed: []string{"go.mod"}, want: all, class: selection.Module},
		{name: "vendor tree selects all", changed: []string{"vendor/modules.txt"}, want: all, class: selection.Module},
		{name: "Go file of a nested module no package depends on selects nothing", changed: []string{"sub/s.go"}, want: []string{}, class: selection.Outside},
		{name: "deleted package directory selects all", deleted: []string{"z/z.go"}, want: all, class: selection.Orphan},
		{name: "file outside every package selects nothing by default", changed: []string{"docs/guide.md"}, want: []string{}, class: selection.Outside},
		{name: "dot directory is outside even with a package at the root", changed: []string{".github/workflows/ci.yml"}, want: []string{}, class: selection.Outside},
		{name: "outside all selects every package", changed: []string{".github/workflows/ci.yml"}, outsideAll: true, want: all, class: selection.Outside},
		{name: "a file a test reads selects that test", changed: []string{"docs/guide.md"}, inputs: map[string][]string{"docs": {"example.com/m/h"}}, want: []string{"h"}, class: selection.Outside},
		{name: "pure require bump selects the importers of the bumped module", changed: []string{"go.mod", "go.sum"}, bumps: []string{"example.com/m/a"}, want: []string{"a", "b", "c", "cmd/srv", "d", "e2e"}, class: selection.Require},
		{name: "go.sum change alone selects the importers of the changed modules", changed: []string{"go.sum"}, bumps: []string{"example.com/m/a"}, want: []string{"a", "b", "c", "cmd/srv", "d", "e2e"}, class: selection.Require},
		{name: "go.sum change that touches no used module selects nothing, spawners included", changed: []string{"go.sum"}, bumps: []string{}, unrecorded: []string{"example.com/m/d", "example.com/m/e2e"}, want: []string{}, class: selection.Require},
		{name: "go.sum change of a used module still selects the unrecorded packages", changed: []string{"go.sum"}, bumps: []string{"example.com/m/a"}, unrecorded: []string{"example.com/m/h"}, want: []string{"a", "b", "c", "cmd/srv", "d", "e2e", "h"}, class: selection.Require},
		{name: "a non-module file still selects the unrecorded packages", changed: []string{"docs/guide.md"}, unrecorded: []string{"example.com/m/h"}, want: []string{"h"}, class: selection.Outside},
		{name: "go.mod change that is not a pure bump selects all", changed: []string{"go.mod"}, want: all, class: selection.Module},
		{name: "ignored file selects nothing", changed: []string{"docs/guide.md"}, ignore: []string{"*.md"}, want: []string{}, class: selection.Ignored},
		{name: "ignored tree", changed: []string{"docs/guide.md"}, ignore: []string{"docs/**"}, want: []string{}, class: selection.Ignored},
		{name: "file embedded by a parent and by its own package selects both", changed: []string{"p/q/data.txt"}, want: []string{"p", "p/q"}, class: selection.Embed},
		{name: "ignore never drops an embedded file", changed: []string{"r/README.md"}, ignore: []string{"*.md"}, want: []string{"r"}, class: selection.Embed},
		{name: "dot directory inside a package is its data", changed: []string{"c/.snapshots/x.txt"}, want: []string{"c"}, class: selection.Data},
		{name: "root package embed from a subdirectory is not outside", changed: []string{"docs/static/page.html"}, want: []string{"."}, class: selection.Embed},
		{name: "root README belongs to the root package", changed: []string{"README.md"}, want: []string{"."}, class: selection.Data},
		{name: "root testdata belongs to the root package", changed: []string{"testdata/shared/case.json"}, want: []string{"."}, class: selection.Testdata},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := selection.Input{Root: root, Packages: pkgs, Universe: universe, Ignore: tc.ignore, OutsideAll: tc.outsideAll, TestInputs: map[string][]string{}, Unrecorded: tc.unrecorded}
			for rel, readers := range tc.inputs {
				in.TestInputs[filepath.Join(root, rel)] = readers
			}
			if tc.bumps != nil {
				in.Bumps = map[string][]string{filepath.Join(root, "go.mod"): tc.bumps, filepath.Join(root, "go.sum"): tc.bumps}
			}
			for _, f := range tc.changed {
				in.Changes = append(in.Changes, selection.Change{Path: filepath.Join(root, f)})
			}
			for _, f := range tc.deleted {
				in.Changes = append(in.Changes, selection.Change{Path: filepath.Join(root, f), Deleted: true})
			}
			res := selection.Select(in)
			if res.Total != len(universe) {
				t.Fatalf("total %d, want %d", res.Total, len(universe))
			}
			if got := res.Files[len(res.Files)-1].Class; got != tc.class && res.Files[0].Class != tc.class {
				t.Errorf("class %v, want %s", res.Files, tc.class)
			}
			if slices.Equal(tc.want, all) {
				if !res.All || len(res.Selected) != len(universe) {
					t.Fatalf("want all, got all=%v %d of %d", res.All, len(res.Selected), len(universe))
				}
				return
			}
			got := []string{}
			for _, s := range res.Selected {
				rel := strings.TrimPrefix(strings.TrimPrefix(s.Package, "example.com/m"), "/")
				if rel == "" {
					rel = "."
				}
				got = append(got, rel)
			}
			slices.Sort(got)
			if res.All || !slices.Equal(got, tc.want) {
				t.Errorf("selected %v (all=%v), want %v", got, res.All, tc.want)
			}
		})
	}
}

func TestReasonNamesTheChangedFileAndOwner(t *testing.T) {
	root, pkgs, universe := setup(t)
	res := selection.Select(selection.Input{Root: root, Packages: pkgs, Universe: universe, Changes: []selection.Change{{Path: filepath.Join(root, "a/a.go")}}})
	for _, s := range res.Selected {
		if s.Package == "example.com/m/c" {
			if s.Trigger != (selection.Trigger{Class: selection.Go, File: "a/a.go", Package: "example.com/m/a"}) {
				t.Fatalf("trigger %+v", s.Trigger)
			}
			return
		}
	}
	t.Fatal("c not selected")
}

func TestNoChangeSelectsNothing(t *testing.T) {
	root, pkgs, universe := setup(t)
	res := selection.Select(selection.Input{Root: root, Packages: pkgs, Universe: universe})
	if res.All || len(res.Selected) != 0 {
		t.Fatalf("selected %v", res.Selected)
	}
}

func TestInertExecConsumerIsLeftOutOfTheSubprocessRule(t *testing.T) {
	root, pkgs, universe := setup(t)
	in := selection.Input{Root: root, Packages: pkgs, Universe: universe, Changes: []selection.Change{{Path: filepath.Join(root, "a/a.go")}}, Inert: map[string]bool{"example.com/m/e2e": true}}
	var got []string
	for _, s := range selection.Select(in).Selected {
		got = append(got, strings.TrimPrefix(s.Package, "example.com/m/"))
	}
	slices.Sort(got)
	if want := []string{"a", "b", "c", "cmd/srv", "d"}; !slices.Equal(got, want) {
		t.Fatalf("selected %v, want %v", got, want)
	}
}
