package reach

import (
	"go/build"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const libA = `package a
type I interface{ Frob() }
type T struct{}
func (T) Frob() { g() }
func F() int { return g() }
func g() int { return 1 }
func H() int { return 2 }
func Use(i I) { i.Frob() }
func Cold() int { return 3 }
`

const testB = `package b
import ("testing"; "x/a")
func TestF(t *testing.T) { a.F() }
func TestH(t *testing.T) { a.H() }
func TestI(t *testing.T) { a.Use(a.T{}) }
func TestCold(t *testing.T) { _ = a.Cold }
`

func std(path string) *Source {
	p, err := build.Default.Import(path, "", 0)
	if err != nil || !p.Goroot {
		return nil
	}
	return &Source{Dir: p.Dir, Files: p.GoFiles}
}

func run(t *testing.T, lib, base string) Plan {
	t.Helper()
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(lib)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(testB)}}}},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(base), Head: []byte(lib)}},
		Universe: []string{"x/a", "x/b"},
	})
	if len(p.Untyped) > 0 {
		t.Fatalf("untyped %v", p.Untyped)
	}
	return p
}

func TestBodyChangeSelectsReachingTests(t *testing.T) {
	head := strings.Replace(libA, "return 1", "return 11", 1)
	got := run(t, head, libA).Tests["x/b"]
	if want := []string{"TestF", "TestI"}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCommentOnlyChangeSelectsNothing(t *testing.T) {
	head := strings.Replace(libA, "func H()", "// H doc.\nfunc  H()", 1)
	p := run(t, head, libA)
	if len(p.Tests["x/b"]) != 0 || p.Changed != 0 || len(p.Build) != 0 {
		t.Fatalf("got %+v", p)
	}
}

func TestInitChangeFallsBackToWholePackages(t *testing.T) {
	p := run(t, libA+"func init() { println(1) }\n", libA)
	if p.Whole["x/b"] == "" {
		t.Fatalf("got %+v", p)
	}
}

func TestSignatureChangeCompilesDependents(t *testing.T) {
	head := strings.Replace(libA, "func Cold() int", "func Cold() int64", 1)
	p := run(t, head, libA)
	if len(p.Tests["x/b"]) == 0 && !slices.Contains(p.Build, "x/b") {
		t.Fatalf("x/b neither built nor tested: %+v", p)
	}
}

type memFacts map[string]Fact

func (m memFacts) Load(key string) (Fact, bool) { f, ok := m[key]; return f, ok }

func (m memFacts) Store(key string, f Fact) { m[key] = f }

func exportOf(t *testing.T, paths ...string) func(string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", append([]string{"list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}"}, paths...)...).Output()
	if err != nil {
		t.Fatalf("go list -export: %v", err)
	}
	files := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if p, f, ok := strings.Cut(line, "\t"); ok && f != "" {
			files[p] = f
		}
	}
	return func(p string) string { return files[p] }
}

func TestExportDataGivesTheSamePlanAsSource(t *testing.T) {
	export := exportOf(t, "testing")
	cases := map[string]string{
		"body":      strings.Replace(libA, "return 1", "return 11", 1),
		"init":      libA + "func init() { println(1) }\n",
		"signature": strings.Replace(libA, "func Cold() int", "func Cold() int64", 1),
		"comment":   strings.Replace(libA, "func H()", "// H doc.\nfunc  H()", 1),
	}
	for name, head := range cases {
		in := func(useExport bool) Plan {
			input := Input{
				Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(testB)}}}},
				Ext:      std,
				Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(libA), Head: []byte(head)}},
				Universe: []string{"x/a", "x/b"},
			}
			if useExport {
				input.Export = export
				input.Facts = memFacts{}
			}
			return Analyze(input)
		}
		if got, want := in(true), in(false); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: export data gave %+v, source gave %+v", name, got, want)
		}
	}
}

func TestExportDataWithoutAFileFallsBackToSource(t *testing.T) {
	head := strings.Replace(libA, "return 1", "return 11", 1)
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(testB)}}}},
		Ext:      std,
		Export:   func(string) string { return "" },
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(libA), Head: []byte(head)}},
		Universe: []string{"x/a", "x/b"},
	})
	if want := []string{"TestF", "TestI"}; !slices.Equal(p.Tests["x/b"], want) {
		t.Fatalf("got %v want %v", p.Tests["x/b"], want)
	}
}
