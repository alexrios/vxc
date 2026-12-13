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

const stateA = `package a
import "os"
var counter int
var other int
func Bump() { counter++ }
func Read() int { return counter }
func Other() int { return other }
func Pure() int { return 1 }
func Shadow() int { counter := 2; return counter }
func Env() { os.Setenv("K", "v") }
`

const stateB = `package b
import ("testing"; "x/a")
func TestBump(t *testing.T) { a.Bump() }
func TestRead(t *testing.T) { _ = a.Read() }
func TestOther(t *testing.T) { _ = a.Other() }
func TestPure(t *testing.T) { _ = a.Pure() }
func TestEnv(t *testing.T) { a.Env() }
`

func runState(t *testing.T, base, head string) Plan {
	t.Helper()
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(stateB)}}}},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(base), Head: []byte(head)}},
		Universe: []string{"x/a", "x/b"},
	})
	if len(p.Untyped) > 0 {
		t.Fatalf("untyped %v", p.Untyped)
	}
	return p
}

func TestWriteToPackageVariableSelectsItsReadersOnly(t *testing.T) {
	head := strings.Replace(stateA, "counter++", "counter += 2", 1)
	p := runState(t, stateA, head)
	if p.Whole["x/b"] != "" {
		t.Fatalf("package widened to whole: %+v", p)
	}
	if want := []string{"TestBump", "TestRead"}; !slices.Equal(p.Tests["x/b"], want) {
		t.Fatalf("got %v want %v", p.Tests["x/b"], want)
	}
}

func TestWriteToProcessStateWidensToWholePackages(t *testing.T) {
	head := strings.Replace(stateA, `"K", "v"`, `"K", "w"`, 1)
	if p := runState(t, stateA, head); p.Whole["x/b"] == "" {
		t.Fatalf("got %+v", p)
	}
}

func TestLocalVariableShadowingAPackageVariableSelectsNoMoreThanItsReaders(t *testing.T) {
	head := strings.Replace(stateA, "counter := 2", "counter := 3", 1)
	p := runState(t, stateA, head)
	if p.Whole["x/b"] != "" || slices.Contains(p.Tests["x/b"], "TestOther") || slices.Contains(p.Tests["x/b"], "TestPure") {
		t.Fatalf("got %+v", p)
	}
}

const aliasA = `package a
type box struct{ n int }
var base = &box{}
var view *box
func Link() { view = base }
func Bump() { base.n++ }
func ReadView() int { return view.n }
func Free() int { return 1 }
`

const aliasB = `package b
import ("testing"; "x/a")
func TestBump(t *testing.T) { a.Bump() }
func TestView(t *testing.T) { a.Link(); _ = a.ReadView() }
func TestFree(t *testing.T) { _ = a.Free() }
`

func TestWriteThroughAnAliasSelectsTheReadersOfTheAlias(t *testing.T) {
	head := strings.Replace(aliasA, "base.n++", "base.n += 2", 1)
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(aliasB)}}}},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(aliasA), Head: []byte(head)}},
		Universe: []string{"x/a", "x/b"},
	})
	if p.Whole["x/b"] != "" || !slices.Contains(p.Tests["x/b"], "TestView") || slices.Contains(p.Tests["x/b"], "TestFree") {
		t.Fatalf("got %+v", p)
	}
}

func TestInertGlobalsAreOnlyInertForTheirWriteMethods(t *testing.T) {
	const lib = "package a\nimport \"os\"\nfunc Out() { os.Stdout.WriteString(\"x\") }\nfunc Shut() { os.Stdin.Close() }\n"
	const tests = "package b\nimport (\"testing\"; \"x/a\")\nfunc TestOut(t *testing.T) { a.Out() }\nfunc TestShut(t *testing.T) { a.Shut() }\nfunc TestOther(t *testing.T) { }\n"
	for name, c := range map[string]struct {
		from, to string
		whole    bool
	}{
		"Stdout.WriteString": {`"x"`, `"y"`, false},
		"Stdin.Close":        {"Close()", "Close(); println()", true},
	} {
		head := strings.Replace(lib, c.from, c.to, 1)
		p := Analyze(Input{
			Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(tests)}}}},
			Ext:      std,
			Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(lib), Head: []byte(head)}},
			Universe: []string{"x/a", "x/b"},
		})
		if got := p.Whole["x/b"] != ""; got != c.whole {
			t.Errorf("%s: whole %v, want %v: %+v", name, got, c.whole, p)
		}
	}
}

func TestTestImportCycleStillTypesAndSelects(t *testing.T) {
	const libA = "package a\ntype I interface{ M() int }\ntype T struct{}\nfunc (T) M() int { return 1 }\nfunc Use(i I) int { return i.M() }\n"
	const testA = "package a\nimport \"x/h\"\nimport \"testing\"\nfunc TestUse(t *testing.T) { _ = h.Helper }\n"
	const libH = "package h\nimport \"x/a\"\nvar Helper = a.Use(a.T{})\n"
	const testH = "package h\nimport \"testing\"\nimport \"x/a\"\nfunc TestH(t *testing.T) { _ = a.Use(a.T{}) }\n"
	head := strings.Replace(libA, "return 1", "return 2", 1)
	p := Analyze(Input{
		Pkgs: []Pkg{
			{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}, {Name: "a_test.go", Kind: Test, Src: []byte(testA)}}},
			{Path: "x/h", Files: []File{{Name: "h.go", Src: []byte(libH)}, {Name: "h_test.go", Kind: Test, Src: []byte(testH)}}},
		},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(libA), Head: []byte(head)}},
		Universe: []string{"x/a", "x/h"},
	})
	if len(p.Untyped) > 0 {
		t.Fatalf("untyped %v", p.Untyped)
	}
	if p.Whole["x/h"] == "" && !slices.Contains(p.Tests["x/h"], "TestH") {
		t.Fatalf("TestH not selected: %+v", p)
	}
}

func TestBodyOnlyChangeNamesItsBaseLines(t *testing.T) {
	head := strings.Replace(libA, "return 1", "return 11", 1)
	got := run(t, head, libA).Body
	if want := []Span{{File: "x/a/a.go", Start: 6, End: 6}}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestChangesThatAreNotAFunctionBodyNameNoLines(t *testing.T) {
	for name, head := range map[string]string{
		"signature":  strings.Replace(libA, "func g() int { return 1 }", "func g(x ...int) int { return 1 }", 1),
		"added func": libA + "func New() int { return 4 }\n",
		"type":       strings.Replace(libA, "type T struct{}", "type T struct{ n int }", 1),
		"var":        libA + "var v = 1\n",
		"init":       libA + "func init() {}\n",
	} {
		if got := run(t, head, libA).Body; got != nil {
			t.Errorf("%s: got %v want none", name, got)
		}
	}
}

func TestRemovedFunctionNamesNoLines(t *testing.T) {
	if got := run(t, libA, libA+"func Gone() int { return 5 }\n").Body; got != nil {
		t.Fatalf("got %v want none", got)
	}
}

func TestTestFileChangeNamesNoLines(t *testing.T) {
	head := strings.Replace(testB, "a.H()", "a.H(); a.F()", 1)
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(libA)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(head)}}}},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/b", Kind: Test, Name: "b_test.go", Base: []byte(testB), Head: []byte(head)}},
		Universe: []string{"x/a", "x/b"},
	})
	if p.Body != nil {
		t.Fatalf("got %v want none", p.Body)
	}
}

func TestTestsThatReachAProcessSpawnAreOpaque(t *testing.T) {
	lib := strings.Replace(libA, "package a\n", "package a\nimport \"os/exec\"\nfunc Spawn() { _ = exec.Command(\"go\", \"build\").Run() }\n", 1)
	bTest := strings.Replace(testB, `func TestCold(`, `func TestSpawn(t *testing.T) { a.Spawn() }
func TestCold(`, 1)
	head := strings.Replace(lib, "return 1", "return 11", 1)
	p := Analyze(Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(bTest)}}}},
		Ext:      std,
		Changes:  []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(lib), Head: []byte(head)}},
		Universe: []string{"x/a", "x/b"},
	})
	if got := p.Opaque["x/b"]; !slices.Equal(got, []string{"TestSpawn"}) {
		t.Fatalf("got %v want [TestSpawn]", got)
	}
}

func TestAnalyzeManyAgreesWithAnalyzeOnEachChangeSet(t *testing.T) {
	head := strings.Replace(libA, "return 1", "return 11", 1)
	bHead := strings.Replace(testB, "a.H()", "a.H(); a.F()", 1)
	in := Input{
		Pkgs:     []Pkg{{Path: "x/a", Files: []File{{Name: "a.go", Src: []byte(head)}}}, {Path: "x/b", Files: []File{{Name: "b_test.go", Kind: Test, Src: []byte(bHead)}}}},
		Ext:      std,
		Universe: []string{"x/a", "x/b"},
	}
	lib := []Change{{Pkg: "x/a", Name: "a.go", Base: []byte(libA), Head: []byte(head)}}
	tst := []Change{{Pkg: "x/b", Kind: Test, Name: "b_test.go", Base: []byte(testB), Head: []byte(bHead)}}
	in.Changes = slices.Concat(lib, tst)
	got := AnalyzeMany(in, lib, tst)
	for i, set := range [][]Change{in.Changes, lib, tst} {
		one := in
		one.Changes = set
		want := Analyze(one)
		if !reflect.DeepEqual(got[i].Tests, want.Tests) || !reflect.DeepEqual(got[i].Whole, want.Whole) || !reflect.DeepEqual(got[i].Body, want.Body) || !reflect.DeepEqual(got[i].Opaque, want.Opaque) {
			t.Errorf("set %d: got %+v want %+v", i, got[i], want)
		}
	}
}
