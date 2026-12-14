package prof

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

func cpuOnly(fn string, ns int64) *Profile {
	return &Profile{
		SampleTypes: []ValueType{{"samples", "count"}, {"cpu", "nanoseconds"}},
		Functions:   []*Function{{ID: 1, Name: fn, StartLine: 1}},
		Locations:   []*Location{{ID: 1, Lines: []Line{{FuncID: 1}}}},
		Samples:     []Sample{{LocationIDs: []uint64{1}, Values: []int64{1, ns}}},
	}
}

func TestPGOProfileWeightsMatchedTests(t *testing.T) {
	r := &Result{Tests: []*TestProfile{
		{Package: "p", Name: "TestHotPath", cpu: cpuOnly("hot", 100)},
		{Package: "p", Name: "TestCold", cpu: cpuOnly("cold", 10)},
	}}
	p, err := r.PGOProfile(regexp.MustCompile("HotPath"), 4)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Total(p.TypeIndex("cpu")); got != 410 {
		t.Errorf("weighted cpu total = %d, want 410", got)
	}
	if top := p.Top(0); top[0].Name != "hot" || top[0].Flat != 400 {
		t.Errorf("top = %+v, want hot with 400", top[0])
	}
}

func TestPGOProfileUnweightedWithoutFilter(t *testing.T) {
	r := &Result{Tests: []*TestProfile{{Name: "TestA", cpu: cpuOnly("a", 7)}}}
	p, err := r.PGOProfile(nil, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Total(p.TypeIndex("cpu")); got != 7 {
		t.Errorf("cpu total = %d, want 7", got)
	}
}

func TestPGOProfileRejectsFilterMatchingNothing(t *testing.T) {
	r := &Result{Tests: []*TestProfile{{Name: "TestA", cpu: cpuOnly("a", 7)}}}
	if _, err := r.PGOProfile(regexp.MustCompile("Missing"), 4); err == nil {
		t.Fatal("want error for a filter matching no test")
	}
}

func TestPGOProfileEncodesToDecodableProfile(t *testing.T) {
	r := &Result{Tests: []*TestProfile{{Name: "TestA", cpu: cpuOnly("a", 7)}}}
	p, err := r.PGOProfile(nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := p.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Total(back.TypeIndex("cpu")); got != 7 {
		t.Errorf("decoded cpu total = %d, want 7", got)
	}
}

func TestTopDiffsShowsOldAndNewShare(t *testing.T) {
	oldP := cpuOnly("hot", 50)
	newP := cpuOnly("hot", 100)
	d := TopDiffs(oldP, newP, 10)
	if len(d) != 1 || d[0].Name != "hot" || d[0].OldPct != 100 || d[0].NewPct != 100 {
		t.Errorf("TopDiffs = %+v", d)
	}
	if got := TopDiffs(&Profile{}, newP, 10); len(got) != 1 || got[0].OldPct != 0 {
		t.Errorf("TopDiffs without old profile = %+v", got)
	}
}

func TestBuildAcceptsGeneratedPGOProfileOnFixture(t *testing.T) {
	ctx := t.Context()
	root := fixtureRoot(t)
	mainDir := filepath.Join(root, "pgomain")
	res, err := ProfileTests(ctx, Options{Root: root, Patterns: []string{"./pgomain"}, Jobs: 1, NoAlloc: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := res.PGOProfile(regexp.MustCompile("HotPath"), 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range TopDiffs(&Profile{}, p, 10) {
		t.Logf("top %6.2f%% %s", d.NewPct, d.Name)
	}
	pgo := filepath.Join(t.TempDir(), "default.pgo")
	f, err := os.Create(pgo)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Encode(f); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "pgomain")
	if err := Build(ctx, mainDir, pgo, out); err != nil {
		t.Fatalf("go build -pgo rejected the profile: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	d, err := Verify(ctx, mainDir, pgo)
	if err != nil {
		t.Fatal(err)
	}
	if d.Without == 0 || d.With == 0 {
		t.Errorf("sizes = %+v", d)
	}
	t.Logf("binary without -pgo %d bytes, with %d bytes", d.Without, d.With)
}

func TestCheckMainRejectsLibraryPackage(t *testing.T) {
	if err := CheckMain(t.Context(), fixtureRoot(t)); err == nil {
		t.Fatal("want error for a non-main package")
	}
	if err := CheckMain(t.Context(), filepath.Join(fixtureRoot(t), "pgomain")); err != nil {
		t.Fatal(err)
	}
}

func TestRunBenchmarksAcceptsPGOFile(t *testing.T) {
	ctx := t.Context()
	pgo := filepath.Join(t.TempDir(), "default.pgo")
	f, err := os.Create(pgo)
	if err != nil {
		t.Fatal(err)
	}
	p := cpuOnly("hot", 100)
	if err := p.Encode(f); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	rs, err := RunBenchmarks(ctx, BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./pgomain"}, Bench: "BenchmarkHotPath", Count: 2, BenchTime: "10ms", Pgo: pgo, BuildDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 || len(rs[0].NsOp) != 2 {
		t.Errorf("results = %+v", rs)
	}
}

func TestRunBenchmarksRejectsBrokenPGOFile(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.pgo")
	if err := os.WriteFile(bad, []byte("not a profile"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := RunBenchmarks(t.Context(), BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./pgomain"}, Bench: "BenchmarkHotPath", Count: 1, BenchTime: "10ms", Pgo: bad, BuildDir: t.TempDir()})
	if err == nil {
		t.Fatal("want go build to reject a non-profile file")
	}
}

func TestRunBenchmarksFailsWhenNoPackageHasTests(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module nobench\n\ngo 1.27.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	_, err := RunBenchmarks(t.Context(), BenchOptions{Root: root, Patterns: []string{"."}, BuildDir: t.TempDir()})
	if err == nil {
		t.Fatal("want an error when no package has tests")
	}
}

func TestPGOProfileFillsStartLinesSoGoBuildAcceptsIt(t *testing.T) {
	root := fixtureRoot(t)
	src := filepath.Join(root, "pgomain", "main.go")
	p := &Profile{
		SampleTypes: []ValueType{{"samples", "count"}, {"cpu", "nanoseconds"}},
		Functions: []*Function{
			{ID: 1, Name: "fixture/pgomain.hotLoop", File: src},
			{ID: 2, Name: "fixture/pgomain.hotLoop.func1", File: src},
			{ID: 3, Name: "fixture/pgomain.digitSum"},
		},
		Locations: []*Location{
			{ID: 1, Lines: []Line{{FuncID: 1, Line: 14}}},
			{ID: 2, Lines: []Line{{FuncID: 2, Line: 15}}},
			{ID: 3, Lines: []Line{{FuncID: 3}}},
		},
		Samples: []Sample{{LocationIDs: []uint64{1, 2, 3}, Values: []int64{1, 100}}},
	}
	r := &Result{Tests: []*TestProfile{{Name: "TestA", cpu: p}}}
	out, err := r.PGOProfile(nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"fixture/pgomain.hotLoop": 12, "fixture/pgomain.hotLoop.func1": 15, "fixture/pgomain.digitSum": 1}
	for _, f := range out.Functions {
		if f.StartLine <= 0 || f.StartLine != want[f.Name] {
			t.Errorf("%s start line = %d, want %d", f.Name, f.StartLine, want[f.Name])
		}
	}
	var buf bytes.Buffer
	if err := out.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "default.pgo")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-pgo="+file, "-o", filepath.Join(t.TempDir(), "bin"), "./pgomain")
	cmd.Dir = root
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build -pgo rejects the profile: %v\n%s", err, msg)
	}
}
