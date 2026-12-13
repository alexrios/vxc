package typed_test

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

func exportFixture(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	edit(t, filepath.Join(dir, "r/r.go"), "N int", "N  int\n\tmu sync.Mutex")
	edit(t, filepath.Join(dir, "r/r.go"), "{ _ = format; _ = args }", "{ fmt.Printf(format, args...) }")
	return dir
}

func goExports(t *testing.T, dir string) func() typed.ExportFiles {
	t.Helper()
	files, err := typed.GoList{}.GoExports(t.Context(), dir, []string{"./..."})
	if err != nil || len(files) == 0 {
		t.Fatalf("go list -export: %v, %d files", err, len(files))
	}
	return func() typed.ExportFiles { return files }
}

type exportRun struct {
	findings []string
	res      typed.Result
	alloc    uint64
}

func runExport(t *testing.T, dir string, store cache.Store, exports func() typed.ExportFiles) exportRun {
	t.Helper()
	as, err := typed.Select([]string{"printf", "copylocks"})
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{}, Store: store, Workers: 2, Version: "v1", Levers: typed.AllLevers(), Exports: exports})
	runtime.ReadMemStats(&after)
	if err != nil || len(res.Errors) > 0 {
		t.Fatal(err, res.Errors)
	}
	out := exportRun{res: res, alloc: after.TotalAlloc - before.TotalAlloc}
	for _, f := range res.Findings {
		rel, _ := filepath.Rel(dir, f.Pos.Filename)
		out.findings = append(out.findings, fmt.Sprintf("%s:%d:%d: %s: %s", rel, f.Pos.Line, f.Pos.Column, f.Rule, f.Message))
	}
	return out
}

func TestExportDataGivesTheFindingsOfASourceRun(t *testing.T) {
	dir := exportFixture(t)
	source := runExport(t, dir, nil, nil)
	exported := runExport(t, dir, nil, goExports(t, dir))
	if len(source.findings) == 0 {
		t.Fatal("the fixture reports nothing, so the comparison proves nothing")
	}
	if !slices.Equal(source.findings, exported.findings) {
		t.Fatalf("source %v, export data %v", source.findings, exported.findings)
	}
	if source.res.Stats.Exported != 0 || exported.res.Stats.Exported == 0 {
		t.Fatalf("exported %d from source, %d from export data", source.res.Stats.Exported, exported.res.Stats.Exported)
	}
}

func TestExportDataFindsAWrapperFactAcrossAnExportedDependency(t *testing.T) {
	dir := exportFixture(t)
	got := runExport(t, dir, nil, goExports(t, dir))
	want := false
	for _, f := range got.findings {
		want = want || strings.Contains(f, "p/p.go") && strings.Contains(f, "printf")
	}
	if !want {
		t.Fatalf("the wrapper q.Logf was not reported through its callee r.Logf: %v", got.findings)
	}
}

func TestADependencyLoadedFromExportDataIsNotParsedOrChecked(t *testing.T) {
	dir := exportFixture(t)
	source := runExport(t, dir, nil, nil)
	exported := runExport(t, dir, nil, goExports(t, dir))
	s, e := source.res.Stats, exported.res.Stats
	if e.Checked+e.Exported != s.Checked || e.Exported != s.Skipped {
		t.Fatalf("source run checked %d of %d, export run checked %d and loaded %d (pre-scan skipped %d)", s.Checked, s.Packages, e.Checked, e.Exported, s.Skipped)
	}
	for _, id := range exported.res.Checked {
		if slices.Contains([]string{"unicode/utf8", "unicode", "math/bits", "internal/bytealg", "sync/atomic", "internal/cpu"}, id) {
			t.Errorf("%s is a plain standard package and must load from export data", id)
		}
	}
	t.Logf("allocated %d bytes from export data, %d from source", exported.alloc, source.alloc)
	if 100*exported.alloc > 85*source.alloc {
		t.Errorf("loading from export data allocated %d bytes, the source run %d: the dependency load path must keep at least 15 percent off it", exported.alloc, source.alloc)
	}
}

func TestMissingExportDataFallsBackToSource(t *testing.T) {
	dir := exportFixture(t)
	source := runExport(t, dir, nil, nil)
	for name, exports := range map[string]func() typed.ExportFiles{
		"no files":     func() typed.ExportFiles { return nil },
		"gone files":   func() typed.ExportFiles { return typed.ExportFiles{"fmt": filepath.Join(dir, "gone.a")} },
		"other lookup": func() typed.ExportFiles { return typed.ExportFiles{"example.com/other": "x"} },
	} {
		got := runExport(t, dir, nil, exports)
		if got.res.Stats.Exported != 0 || !slices.Equal(got.findings, source.findings) {
			t.Errorf("%s: exported %d, findings %v, want %v", name, got.res.Stats.Exported, got.findings, source.findings)
		}
	}
}

func TestACachedRunAfterAnExportRunKeepsTheFindings(t *testing.T) {
	dir := exportFixture(t)
	store := cache.NewMemory()
	exports := goExports(t, dir)
	first := runExport(t, dir, store, exports)
	second := runExport(t, dir, store, exports)
	if !slices.Equal(first.findings, second.findings) || second.res.Stats.Checked != 0 {
		t.Fatalf("first %v, second %v checked %d", first.findings, second.findings, second.res.Stats.Checked)
	}
	third := runExport(t, dir, store, nil)
	if !slices.Equal(first.findings, third.findings) {
		t.Fatalf("a source run over an export run's cache reported %v, want %v", third.findings, first.findings)
	}
}

func TestTheExportLeverTurnsTheLoadOff(t *testing.T) {
	dir := exportFixture(t)
	as, err := typed.Select([]string{"printf", "copylocks"})
	if err != nil {
		t.Fatal(err)
	}
	levers := typed.AllLevers()
	levers.ExportData = false
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{}, Workers: 2, Version: "v1", Levers: levers, Exports: goExports(t, dir)})
	if err != nil || len(res.Errors) > 0 || res.Stats.Exported != 0 {
		t.Fatalf("%v %v exported %d", err, res.Errors, res.Stats.Exported)
	}
}

func lateProvider(files typed.ExportFiles, after int) func() typed.ExportFiles {
	var calls atomic.Int64
	return func() typed.ExportFiles {
		if int(calls.Add(1)) <= after {
			return nil
		}
		return files
	}
}

func TestExportFilesThatArriveMidRunChangeNothingButTheWork(t *testing.T) {
	dir := exportFixture(t)
	source := runExport(t, dir, nil, nil)
	files := goExports(t, dir)()
	for _, after := range []int{0, 5, 20, 1000} {
		got := runExport(t, dir, nil, lateProvider(files, after))
		if !slices.Equal(got.findings, source.findings) {
			t.Errorf("after %d lookups: %v, want %v", after, got.findings, source.findings)
		}
		if after == 1000 && got.res.Stats.Exported != 0 {
			t.Errorf("exports that never arrive were used: %d", got.res.Stats.Exported)
		}
	}
}

func TestTheCacheKeysDoNotDependOnWhenTheExportFilesArrived(t *testing.T) {
	dir := exportFixture(t)
	files := goExports(t, dir)()
	store := cache.NewMemory()
	first := runExport(t, dir, store, lateProvider(files, 20))
	if first.res.Stats.Exported == 0 || first.res.Stats.Exported == first.res.Stats.Skipped {
		t.Fatalf("the first run should load some packages from export data and check others, loaded %d of %d", first.res.Stats.Exported, first.res.Stats.Skipped)
	}
	second := runExport(t, dir, store, func() typed.ExportFiles { return files })
	if second.res.Stats.Checked != 0 || !slices.Equal(first.findings, second.findings) {
		t.Fatalf("a rerun with every file known checked %d packages, findings %v want %v", second.res.Stats.Checked, second.findings, first.findings)
	}
}
