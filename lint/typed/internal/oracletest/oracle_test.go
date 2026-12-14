package oracletest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed"
)

func TestMain(m *testing.M) {
	os.Exit(RunPinned(m))
}

func intercept(a *analysis.Analyzer, mutate func([]analysis.Diagnostic) []analysis.Diagnostic) *analysis.Analyzer {
	m := &analysis.Analyzer{Name: a.Name, Doc: a.Doc, Requires: a.Requires}
	m.Run = func(pass *analysis.Pass) (any, error) {
		ds, err := Diagnose(pass, a)
		for _, d := range mutate(ds) {
			pass.Report(d)
		}
		return nil, err
	}
	return m
}

func each(change func(*analysis.Diagnostic)) func([]analysis.Diagnostic) []analysis.Diagnostic {
	return func(ds []analysis.Diagnostic) []analysis.Diagnostic {
		out := slices.Clone(ds)
		if len(out) > 0 {
			change(&out[0])
		}
		return out
	}
}

func TestTheOracleCatchesAWrongCheck(t *testing.T) {
	t.Parallel()
	wrong := []struct {
		name, check string
		mutate      func([]analysis.Diagnostic) []analysis.Diagnostic
		caught      bool
	}{
		{"an identical check", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return ds }, false},
		{"a lost finding", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return ds[min(1, len(ds)):] }, true},
		{"an extra finding", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return append(ds, ds[:min(1, len(ds))]...) }, true},
		{"a changed message", "S1038", each(func(d *analysis.Diagnostic) { d.Message += "." }), true},
		{"a position one column off", "S1038", each(func(d *analysis.Diagnostic) { d.Pos++ }), true},
		{"an end one column off", "S1038", each(func(d *analysis.Diagnostic) { d.End-- }), true},
		{"a lost fix", "QF1010", each(func(d *analysis.Diagnostic) { d.SuggestedFixes = nil }), true},
		{"a changed fix", "QF1010", each(func(d *analysis.Diagnostic) {
			fix := d.SuggestedFixes[0]
			fix.TextEdits = []analysis.TextEdit{{Pos: fix.TextEdits[0].Pos, End: fix.TextEdits[0].End, NewText: []byte("string(x)")}}
			d.SuggestedFixes = []analysis.SuggestedFix{fix}
		}), true},
	}
	for _, w := range wrong {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			if !Selected(t, w.check) {
				t.Logf("-oracle.rules leaves %s out", w.check)
				return
			}
			f := Fixture{Set: "upstream", Check: w.check, Version: "go1.0", Dir: Testdata("upstream", w.check, "go1.0")}
			v := f.Compare(t, []Pair{{Want: hosted[w.check], Got: intercept(hosted[w.check], w.mutate)}})[w.check]
			if v.Compared == 0 {
				t.Fatal("nothing was compared")
			}
			if caught := len(v.Diffs) > 0; caught != w.caught {
				t.Fatalf("the oracle reported %d differences over %d diagnostics; caught = %v, want %v", len(v.Diffs), v.Compared, caught, w.caught)
			}
			t.Logf("%d diagnostics compared, %d differences, first: %.160s", v.Compared, len(v.Diffs), strings.Join(v.Diffs[:min(1, len(v.Diffs))], ""))
		})
	}
}

func TestTheOracleRefusesAFixtureThatCompilesNothing(t *testing.T) {
	t.Parallel()
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "go.mod"), []byte("module example.com/broken\n\ngo 1.18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "a.go"), []byte("package a\n\nvar x int = \"not an int\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	as := []typed.Analyzer{oracle(Pair{Want: hosted["SA4000"], Got: hosted["SA4000"]}, &Verdict{})}
	res, err := typed.Run(t.Context(), typed.Options{Dir: broken, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{}, Levers: typed.AllLevers()})
	if err != nil {
		t.Fatal(err)
	}
	if typeErrors(broken, res, false) == nil {
		t.Fatal("a package that does not type-check passed the oracle")
	}

	f := Fixture{Set: "upstream", Check: "SA4000", Version: "go1.18", Dir: t.TempDir()}
	if err := f.Uncompared(map[string]*Verdict{"SA4000": {}}); err == nil {
		t.Fatal("a fixture that compares zero diagnostics passed without an opt-out")
	}
	if err := os.WriteFile(filepath.Join(f.Dir, noDiagnostics), []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Uncompared(map[string]*Verdict{"SA4000": {}}); err == nil {
		t.Fatal("an opt-out without a reason passed")
	}
	if err := os.WriteFile(filepath.Join(f.Dir, noDiagnostics), []byte("clean: no duplicated values to report\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Uncompared(map[string]*Verdict{"SA4000": {}}); err != nil {
		t.Fatalf("an opt-out with a reason was refused: %v", err)
	}
	if err := f.Uncompared(map[string]*Verdict{"SA4000": {Compared: 1}}); err != nil {
		t.Fatalf("a fixture that compared diagnostics was refused: %v", err)
	}
}

func TestRecordedPositionsDoNotDependOnTheBuildCacheName(t *testing.T) {
	const line = `ST1000 %s/60/60047a4d-d:5:1..5:12: "at least one file"`
	want := fmt.Sprintf(line, "go-build")
	for _, cache := range []string{"/workspace/cache/go-build/", "/work/gocache/", "/x/y/vxc-cache-123/"} {
		got := withoutCache(fmt.Sprintf(line, strings.TrimSuffix(cache, "/")), "/mod", cache)
		if got != want {
			t.Errorf("cache %q: got %q, want %q", cache, got, want)
		}
	}
}

func TestRecordedPositionsDoNotDependOnTheHost(t *testing.T) {
	const dupl = `dupl a.go:1:1..0: "1-126 lines are duplicate of ` + "`%sb.go:1-126`" + `"`
	const std = `modernize %s/src/bytes/buffer.go:262:5..9300: "minmax"`
	for _, host := range []struct{ wd, tmp, goroot string }{
		{"/work/src/project/lint/typed/native", "/tmp/TestA/001", "/opt/tools/go/1.27.3"},
		{"/checkout/lint/typed/native", "/tmp/TestB/002", "/sdk/go1.27.3/go"},
		{"/build/work/project/lint/typed/native", "/build/work/temp/TestC/003", "/toolchain/go/1.27.3/x64"},
	} {
		rel, err := filepath.Rel(host.wd, host.tmp)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := machineIndependentOn(fmt.Sprintf(dupl, rel+"/"), host.tmp, host.wd, host.goroot), fmt.Sprintf(dupl, ""); got != want {
			t.Errorf("%s: got %q, want %q", host.wd, got, want)
		}
		if got, want := machineIndependentOn(fmt.Sprintf(std, host.goroot), host.tmp, host.wd, host.goroot), fmt.Sprintf(std, "$GOROOT"); got != want {
			t.Errorf("%s: got %q, want %q", host.goroot, got, want)
		}
	}
}

func TestRecordsHoldNoHostPath(t *testing.T) {
	hostPath := regexp.MustCompile(`/home/|/tmp/|/root/|/Users/|\.\./|/go1\.[0-9]+\.[0-9]+/`)
	err := filepath.WalkDir(Testdata("recorded"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return err
		}
		for i, l := range recordLines(data) {
			if m := hostPath.FindString(l); m != "" {
				t.Errorf("%s:%d holds the host path %q; the record must not depend on the host that wrote it", path, i+1, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRecordedPositionsDoNotDependOnTheCgoBuild(t *testing.T) {
	const line = `unused %s:44:5..0:0: "var %sCfunc_add is unused"`
	want := fmt.Sprintf(line, "go-build/cgo-d", "_cgo_X_")
	for _, build := range []struct{ file, prefix string }{
		{"go-build/89/898786416e1c96b74ec1116e37aa6b166afae889007e02a92b4abc343b32bc9c-d", "_cgo_83840d5da9b9_"},
		{"/workspace/cache/go-build/51/51e1aa0c7c3f3d6a1c1e7c1b0b1a0f4e5d6c7b8a9f0e1d2c3b4a5968778695a4-d", "_cgo_0123456789ab_"},
	} {
		got := withoutCache(fmt.Sprintf(line, build.file, build.prefix), "/mod", "/workspace/cache/go-build/")
		if got != want {
			t.Errorf("%s: got %q, want %q", build.file, got, want)
		}
	}
	if got := withoutCache(`ST1000 go-build/60/60047a4d-d:5:1..5:12: "_cgo_short_"`, "/mod", "/c/"); got != `ST1000 go-build/60/60047a4d-d:5:1..5:12: "_cgo_short_"` {
		t.Errorf("a name that is no cgo build file changed: %q", got)
	}
}
