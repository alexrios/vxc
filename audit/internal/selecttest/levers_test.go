package selecttest

import (
	"slices"
	"testing"
)

func (r *repo) rerecord() {
	r.t.Helper()
	r.commit("snapshot")
	m, err := Record(r.t.Context(), r.dir, []string{"./..."})
	if err != nil {
		r.t.Fatal(err)
	}
	r.m = m
}

func (r *repo) selectionWith(lv Levers) Result {
	r.t.Helper()
	res, err := SelectWith(r.t.Context(), r.dir, r.m, r.m.Base, []string{"./..."}, lv)
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

func wantKeys(t *testing.T, res Result, want []string) {
	t.Helper()
	got := sortedKeys(keysOf(res))
	want = slices.Clone(want)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("selected %v, want %v", got, want)
	}
}

func TestDeclLeverNarrowsPackageVars(t *testing.T) {
	cases := []struct {
		name string
		edit func(*repo)
		want []string
	}{
		{
			name: "const-like var selects the tests of the functions that mention it",
			edit: func(r *repo) { r.replace("core/core.go", "var Scale = 2", "var Scale = 3") },
			want: []string{corePkg + ".TestDouble", corePkg + ".TestQuad", appPkg + ".TestVolume", appPkg + ".TestArea"},
		},
		{
			name: "var in app selects only the tests of its readers",
			edit: func(r *repo) { r.replace("app/app.go", "var Offset = 1", "var Offset = 2") },
			want: []string{appPkg + ".TestVolume"},
		},
		{
			name: "new function is inert",
			edit: func(r *repo) { r.write("core/extra.go", "package core\n\nfunc Extra() int {\n\treturn 7\n}\n") },
			want: nil,
		},
		{
			name: "new init selects every dependent test",
			edit: func(r *repo) { r.write("core/extra.go", "package core\n\nfunc init() {\n\tScale = 2\n}\n") },
			want: allFixtureTests,
		},
		{
			name: "new import selects every dependent test",
			edit: func(r *repo) {
				r.replace("core/core.go", "package core\n", "package core\n\nimport _ \"embed\"\n")
			},
			want: allFixtureTests,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			c.edit(r)
			r.commit("edit")
			wantKeys(t, r.selectionWith(Levers{Decl: true}), c.want)
		})
	}
}

func TestDeclLeverBodyOutsideBlocksSelectsCoveringTests(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "func Triple(n int) int {", "func Triple(n int) (out int) {")
	r.replace("core/core.go", "return n * 3", "return n * 3")
	r.commit("signature")
	wantKeys(t, r.selectionWith(Levers{Decl: true}), []string{corePkg + ".TestTriple", appPkg + ".TestArea"})
}

func TestDeadLeverIgnoresChangesNoTestReaches(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "func Quad(", "func Unused(n int) int {\n\tif n > 0 {\n\t\treturn n\n\t}\n\treturn -n\n}\n\nfunc Quad(")
	r.rerecord()
	if len(r.m.Dead) == 0 {
		t.Fatal("map has no dead blocks")
	}
	r.replace("core/core.go", "return -n", "return n - 1")
	r.commit("edit")
	wantKeys(t, r.selectionWith(Levers{Dead: true}), nil)
	if res := r.selectionWith(Levers{}); res.Selected != res.Total {
		t.Fatalf("without the lever selected %d of %d, want every test", res.Selected, res.Total)
	}
}

func TestNonGoLeverMapsFiles(t *testing.T) {
	r := newRepo(t)
	r.write("core/testdata/in.txt", "a\n")
	r.write("README.md", "docs\n")
	r.rerecord()
	r.write("core/testdata/in.txt", "b\n")
	r.write("README.md", "more docs\n")
	r.commit("edit")
	wantKeys(t, r.selectionWith(Levers{NonGo: true}), []string{corePkg + ".TestDouble", corePkg + ".TestTriple", corePkg + ".TestQuad"})
	if res := r.selectionWith(Levers{}); res.Selected != res.Total {
		t.Fatalf("without the lever selected %d of %d, want every test", res.Selected, res.Total)
	}
}

func TestNonGoLeverKeepsMentionedFiles(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "var Scale = 2", "var Scale = 2\n\nvar Doc = \"notes.txt\"")
	r.write("notes.txt", "a\n")
	r.rerecord()
	r.write("notes.txt", "b\n")
	r.commit("edit")
	res := r.selectionWith(Levers{NonGo: true})
	if res.Selected != res.Total {
		t.Fatalf("a file named in a source selected %d of %d, want every dependent", res.Selected, res.Total)
	}
}

func TestNewTestsAreSelectedNotRejected(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core_test.go", "func TestQuad(", "func TestFresh(t *testing.T) {}\n\nfunc TestQuad(")
	r.commit("test")
	res := r.selectionWith(Levers{})
	got := keysOf(res)
	if !got[corePkg+".TestFresh"] {
		t.Fatalf("new test missing from %v", sortedKeys(got))
	}
	if res.Total != len(allFixtureTests)+1 {
		t.Fatalf("total %d, want %d", res.Total, len(allFixtureTests)+1)
	}
}

func TestParseLeversRoundTrips(t *testing.T) {
	for _, in := range []string{"none", "dead", "dead,decl", "dead,decl,nongo"} {
		lv, err := ParseLevers(in)
		if err != nil {
			t.Fatal(err)
		}
		if lv.String() != in {
			t.Fatalf("ParseLevers(%q).String() = %q", in, lv.String())
		}
	}
	if all, _ := ParseLevers("all"); all != AllLevers {
		t.Fatal("all is not AllLevers")
	}
	if _, err := ParseLevers("bogus"); err == nil {
		t.Fatal("unknown lever accepted")
	}
}

func TestTestDeclLeverSelectsChangedTestsAndTheirHelpers(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core_test.go", "func TestDouble(", "func twice(n int) int { return n * 2 }\n\nfunc TestDouble(")
	r.replace("core/core_test.go", "Double(2); got != 4", "Double(2); got != twice(2)")
	r.rerecord()
	lv := Levers{TestDecl: true}
	r.replace("core/core_test.go", "func TestTriple(t *testing.T) {\n\tif got := Triple(2); got != 6", "func TestTriple(t *testing.T) {\n\tif got := Triple(2); got != 3*2")
	r.commit("edit")
	wantKeys(t, r.selectionWith(lv), []string{corePkg + ".TestTriple"})
	r.replace("core/core_test.go", "n * 2 }", "2 * n }")
	r.commit("helper")
	wantKeys(t, r.selectionWith(lv), []string{corePkg + ".TestTriple", corePkg + ".TestDouble"})
	r.replace("core/core_test.go", "import \"testing\"", "import (\n\t\"testing\"\n\t_ \"embed\"\n)")
	r.commit("import")
	wantKeys(t, r.selectionWith(lv), []string{corePkg + ".TestTriple", corePkg + ".TestDouble", corePkg + ".TestQuad"})
}

func TestTestMainIsNotATest(t *testing.T) {
	if isTestFuncName("TestMain") || !isTestFuncName("TestA") || !isTestFuncName("Test") || isTestFuncName("Testing") || !isTestFuncName("ExampleFoo") {
		t.Fatal("isTestFuncName misclassifies a name")
	}
}

func TestDeclLeverAcceptsPlainStdlibImportsAndErrorVars(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "package core\n", "package core\n\nimport \"errors\"\n\nvar ErrNone = errors.New(\"none\")\n")
	r.commit("edit")
	wantKeys(t, r.selectionWith(Levers{Decl: true}), nil)
}

func TestDeclLeverRejectsRegisteringImports(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "package core\n", "package core\n\nimport \"image/png\"\n\nvar _ = png.Decode\n")
	r.commit("edit")
	wantKeys(t, r.selectionWith(Levers{Decl: true}), allFixtureTests)
}

func TestDeclLeverIgnoresAddedVarsInInitOrder(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "var Scale = 2\n", "var First = 1\n\nvar Scale = 2\n")
	r.commit("edit")
	wantKeys(t, r.selectionWith(Levers{Decl: true}), nil)
}
