package perf

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func fixtureDir(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func fixtureFindings(t *testing.T, name string) (string, []report.Finding) {
	t.Helper()
	dir := fixtureDir(t, name)
	pkg := golist.Package{ImportPath: "fixture/" + name, Dir: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		switch {
		case strings.HasSuffix(e.Name(), "_test.go"):
			pkg.TestGoFiles = append(pkg.TestGoFiles, e.Name())
		case strings.HasSuffix(e.Name(), ".go"):
			pkg.GoFiles = append(pkg.GoFiles, e.Name())
		}
	}
	got, err := Check(dir, []golist.Package{pkg})
	if err != nil {
		t.Fatal(err)
	}
	return dir, got
}

var wantName = regexp.MustCompile(`Pos((?:\d{3})(?:and\d{3})*)`)

func enclosing(t *testing.T, dir string) func(file string, line int) string {
	t.Helper()
	type span struct {
		name       string
		start, end int
	}
	spans := map[string][]span{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				spans[e.Name()] = append(spans[e.Name()], span{fd.Name.Name, fset.Position(fd.Pos()).Line, fset.Position(fd.End()).Line})
			}
		}
	}
	return func(file string, line int) string {
		for _, s := range spans[file] {
			if line >= s.start && line <= s.end {
				return s.name
			}
		}
		return "<package scope>"
	}
}

func wantedPairs(t *testing.T, dir string) []string {
	t.Helper()
	var want []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if m := wantName.FindStringSubmatch(fd.Name.Name); m != nil {
				for _, id := range strings.Split(m[1], "and") {
					want = append(want, "VXA"+id+" "+fd.Name.Name)
				}
			}
		}
	}
	slices.Sort(want)
	return want
}

func TestRulesPrecisionAndRecall(t *testing.T) {
	dir, findings := fixtureFindings(t, "rules")
	where := enclosing(t, dir)
	var got []string
	for _, f := range findings {
		got = append(got, f.Rule+" "+where(filepath.Base(f.File), f.Line))
	}
	slices.Sort(got)
	got = slices.Compact(got)
	want := wantedPairs(t, dir)
	var fp, fn []string
	for _, g := range got {
		if !slices.Contains(want, g) {
			fp = append(fp, g)
		}
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			fn = append(fn, w)
		}
	}
	tp := len(want) - len(fn)
	precision, recall := float64(tp)/float64(tp+len(fp)), float64(tp)/float64(tp+len(fn))
	t.Logf("fixture rules: %d expected, precision %.2f, recall %.2f", len(want), precision, recall)
	if len(fp) > 0 || len(fn) > 0 {
		t.Fatalf("false positives %v, false negatives %v", fp, fn)
	}
	for _, f := range findings {
		if f.Name == "" || f.Hint == "" || f.Evidence == "" || f.Fix == nil || f.Fix.Prompt == "" || f.Fix.Explanation == "" {
			t.Errorf("incomplete finding %+v", f)
		}
	}
}

func TestPatchesOfRules(t *testing.T) {
	dir, findings := fixtureFindings(t, "rules")
	where := enclosing(t, dir)
	wantPatch := []string{
		"VXA200 Pos200Simple", "VXA200 Pos200Loop", "VXA200 Pos200Posix", "VXA200 Pos200Concat", "VXA200 Pos200Alias", "VXA200 Pos200and201Var", "VXA200 Pos200Helper", "VXA200 TestPos200Loop",
		"VXA201 Pos201Contains", "VXA201 Pos201Prefix", "VXA201 Pos201Suffix", "VXA201 Pos201Equal", "VXA201 Pos201Escaped", "VXA201 Pos201Alias",
		"VXA202 Pos202Name", "VXA202 Pos202Unnamed", "VXA202 Pos202Alias",
	}
	var got []string
	for _, f := range findings {
		if f.Fix.Patch != "" {
			got = append(got, f.Rule+" "+where(filepath.Base(f.File), f.Line))
		}
	}
	slices.Sort(got)
	slices.Sort(wantPatch)
	if !slices.Equal(got, wantPatch) {
		t.Fatalf("patches\n got %v\nwant %v", got, wantPatch)
	}
}

func TestPatchesCompile(t *testing.T) {
	for _, name := range []string{"rules", "solo"} {
		dir, findings := fixtureFindings(t, name)
		for _, f := range findings {
			if f.Fix.Patch == "" {
				continue
			}
			t.Run(f.Rule+"/"+f.File+"/"+strconv.Itoa(f.Line), func(t *testing.T) {
				abs := filepath.Join(dir, f.File)
				src, err := os.ReadFile(abs)
				if err != nil {
					t.Fatal(err)
				}
				out, err := applyPatch(string(src), f.Fix.Patch)
				if err != nil {
					t.Fatal(err)
				}
				tmp := t.TempDir()
				changed := filepath.Join(tmp, "x.go")
				if err := os.WriteFile(changed, []byte(out), 0o600); err != nil {
					t.Fatal(err)
				}
				overlay := filepath.Join(tmp, "o.json")
				body := `{"Replace":{"` + abs + `":"` + changed + `"}}`
				if err := os.WriteFile(overlay, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("go", "build", "-o", os.DevNull, "-overlay", overlay, ".")
				cmd.Dir = dir
				if res, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("patched file does not build: %v\n%s\n%s", err, res, f.Fix.Patch)
				}
			})
		}
	}
}

func TestPatchTexts(t *testing.T) {
	dir, findings := fixtureFindings(t, "rules")
	where := enclosing(t, dir)
	var src string
	apply := func(rule, fn string) string {
		t.Helper()
		for _, f := range findings {
			if f.Rule == rule && where(filepath.Base(f.File), f.Line) == fn && f.Fix.Patch != "" {
				b, err := os.ReadFile(filepath.Join(dir, f.File))
				if err != nil {
					t.Fatal(err)
				}
				src = string(b)
				out, err := applyPatch(src, f.Fix.Patch)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
		}
		t.Fatalf("no patch for %s %s", rule, fn)
		return ""
	}
	cases := []struct{ rule, fn, has, lacks string }{
		{"VXA200", "Pos200Simple", "var re = regexp.MustCompile(`^[a-z]+\\d$`)", "\tre := regexp.MustCompile(`^[a-z]+\\d$`)"},
		{"VXA201", "Pos201Equal", `!(s == "foo")`, "MustCompile(`^foo$`)"},
		{"VXA201", "Pos201Prefix", `strings.HasPrefix(s, "foo")`, "MustCompile(`^foo`)"},
		{"VXA201", "Pos201Suffix", `strings.HasSuffix(s, "bar")`, ""},
		{"VXA201", "Pos201Escaped", `strings.Contains(s + "!", "a.b")`, ""},
		{"VXA202", "Pos202Name", "filepath.WalkDir(root", "filepath.Walk(root, func(p string, info os.FileInfo, err error) error {\n\t\tif err != nil {"},
	}
	for _, c := range cases {
		out := apply(c.rule, c.fn)
		if !strings.Contains(out, c.has) {
			t.Errorf("%s %s: patched file lacks %q", c.rule, c.fn, c.has)
		}
		if c.lacks != "" && strings.Count(out, c.lacks) != strings.Count(src, c.lacks)-1 {
			t.Errorf("%s %s: patch did not remove exactly one %q", c.rule, c.fn, c.lacks)
		}
	}
	_, solo := fixtureFindings(t, "solo")
	for _, f := range solo {
		src, err := os.ReadFile(filepath.Join(fixtureDir(t, "solo"), f.File))
		if err != nil {
			t.Fatal(err)
		}
		out, err := applyPatch(string(src), f.Fix.Patch)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, `"regexp"`) || strings.Contains(out, `"os"`) {
			t.Errorf("%s: unused import kept:\n%s", f.File, out)
		}
	}
}

func TestDiffRoundTrip(t *testing.T) {
	var a, b []string
	for i := range 60 {
		a = append(a, "line"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	b = slices.Clone(a)
	b = slices.Insert(b, 2, "inserted")
	b = slices.Delete(b, 40, 42)
	b[55] = "changed"
	oldS, newS := strings.Join(a, "\n")+"\n", strings.Join(b, "\n")+"\n"
	patch := unifiedDiff("f.go", oldS, newS)
	if strings.Count(patch, "@@ -") != 3 {
		t.Fatalf("want three hunks:\n%s", patch)
	}
	got, err := applyPatch(oldS, patch)
	if err != nil || got != newS {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err := applyPatch(newS, patch); err == nil {
		t.Fatal("patch applied to the wrong file")
	}
}

func assertProven(t *testing.T, fixture string, runs int) {
	t.Helper()
	dir, findings := fixtureFindings(t, fixture)
	proofs, err := Prove(t.Context(), dir, findings, ProveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 1 {
		t.Fatalf("want 1 proof, got %+v", proofs)
	}
	p := proofs[0]
	t.Logf("%s %s:%d before %.1f ms, after %.1f ms, runs %d, p %.4f, significant %v, tests pass %v: %s", p.Rule, p.File, p.Line, p.BeforeMS, p.AfterMS, p.Runs, p.P, p.Significant, p.TestsPass, p.Note)
	if !p.Significant || !p.TestsPass || p.AfterMS >= p.BeforeMS || p.Runs != runs {
		t.Errorf("not proven: %+v", p)
	}
}

func TestProveMeasuresRegexpHoist(t *testing.T) {
	assertProven(t, "slow", 5)
}

func TestProveMeasuresLiteralRegexp(t *testing.T) {
	assertProven(t, "slowlit", 5)
}

func TestProveUsesCovering(t *testing.T) {
	dir, findings := fixtureFindings(t, "slow")
	var asked []int
	cover := func(file string, line int) []report.TestRef {
		asked = append(asked, line)
		return []report.TestRef{{Name: "TestValid"}}
	}
	proofs, err := Prove(t.Context(), dir, findings, ProveOptions{Runs: 3, Covering: cover})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || len(proofs) != 1 || proofs[0].Runs != 3 || !proofs[0].TestsPass {
		t.Fatalf("asked %v, proofs %+v", asked, proofs)
	}
	none := func(string, int) []report.TestRef { return nil }
	proofs, err = Prove(t.Context(), dir, findings, ProveOptions{Covering: none})
	if err != nil || len(proofs) != 1 || proofs[0].Runs != 0 || !strings.Contains(proofs[0].Note, "no test covers") {
		t.Fatalf("uncovered proofs %+v, err %v", proofs, err)
	}
}

func TestProveLeavesDiskUntouched(t *testing.T) {
	dir, findings := fixtureFindings(t, "slow")
	before, err := os.ReadFile(filepath.Join(dir, "slow.go"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Prove(t.Context(), dir, findings, ProveOptions{Runs: 2}); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "slow.go"))
	if err != nil || string(before) != string(after) {
		t.Fatal("source changed on disk")
	}
}
