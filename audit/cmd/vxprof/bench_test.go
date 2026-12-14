package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func benchCacheInTemp(t *testing.T) {
	t.Helper()
	prev, base := benchCacheRoot, t.TempDir()
	benchCacheRoot = func() (string, error) { return base, nil }
	t.Cleanup(func() { benchCacheRoot = prev })
}

func benchExec(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	benchCacheInTemp(t)
	return exec(t, args...)
}

func TestBenchCommandWritesJSON(t *testing.T) {
	code, out, errs := benchExec(t, "bench", "-C", fixture(t), "-count", "5", "-benchtime", "10ms", "-format", "json", "./benchy")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var doc prof.Output
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	found := false
	for _, b := range doc.Benchmarks {
		found = found || b.Name == "BenchmarkFast"
	}
	if doc.Mode != "bench" || !found {
		t.Errorf("mode=%q benchmarks=%+v", doc.Mode, doc.Benchmarks)
	}
}

func TestBenchBudgetRoundTrip(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	root := fixture(t)
	if code, _, errs := benchExec(t, "bench", "-C", root, "-count", "5", "-benchtime", "10ms", "-budget", budget, "-update", "-format", "ai", "./benchy"); code != 0 {
		t.Fatalf("update exit %d: %s", code, errs)
	}
	data, err := os.ReadFile(budget)
	if err != nil || !strings.Contains(string(data), `"benchmarks"`) {
		t.Fatalf("budget file: %v\n%s", err, data)
	}
	if code, out, errs := benchExec(t, "bench", "-C", root, "-count", "5", "-benchtime", "10ms", "-budget", budget, "-tol-ns", "10", "-format", "ai", "./benchy"); code != 0 {
		t.Errorf("check exit %d: %s\n%s", code, errs, out)
	}
}

func TestBenchBudgetCatchesInjectedSlowdown(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	root := fixture(t)
	t.Setenv("BENCHY_SLEEP_US", "0")
	if code, _, errs := benchExec(t, "bench", "-C", root, "-bench", "BenchmarkSlowable", "-count", "5", "-benchtime", "10ms", "-budget", budget, "-update", "-format", "json", "./benchy"); code != 0 {
		t.Fatalf("update exit %d: %s", code, errs)
	}
	t.Setenv("BENCHY_SLEEP_US", "500")
	code, out, errs := benchExec(t, "bench", "-C", root, "-bench", "BenchmarkSlowable", "-count", "5", "-benchtime", "10ms", "-budget", budget, "-format", "json", "./benchy")
	if code != 1 {
		t.Fatalf("exit %d, want 1: %s\n%s", code, errs, out)
	}
	var doc prof.Output
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	for _, v := range doc.Verdicts {
		if v.Metric == "bench_ns_op" && v.Regression {
			return
		}
	}
	t.Errorf("no bench_ns_op regression in %+v", doc.Verdicts)
}

func TestBenchBudgetNeedsFiveSamples(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	if code, _, errs := benchExec(t, "bench", "-C", fixture(t), "-count", "3", "-budget", budget, "./benchy"); code != 2 || !strings.Contains(errs, "at least 5 samples") {
		t.Errorf("exit %d, want 2 with the sample message: %s", code, errs)
	}
}

func TestBenchBudgetCountsSamplesAcrossProcesses(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	if code, _, errs := benchExec(t, "bench", "-C", fixture(t), "-count", "3", "-processes", "2", "-benchtime", "5ms", "-budget", budget, "./benchy"); code != 0 {
		t.Errorf("3 x 2 samples must satisfy the gate: exit %d: %s", code, errs)
	}
	if code, _, _ := benchExec(t, "bench", "-C", fixture(t), "-count", "2", "-processes", "2", "-budget", budget, "./benchy"); code != 2 {
		t.Errorf("2 x 2 samples must be refused: exit %d", code)
	}
}

func TestBenchBuildDirIsStablePerRoot(t *testing.T) {
	benchCacheInTemp(t)
	a, b := benchBuildDir(fixture(t)), benchBuildDir(fixture(t))
	if a == "" || a != b || a == benchBuildDir(t.TempDir()) {
		t.Errorf("build dir must be stable per root: %q, %q", a, b)
	}
}

func TestPairedProcessesReachTwentyPairs(t *testing.T) {
	for _, c := range []struct{ count, processes, want int }{{3, 1, 7}, {10, 1, 2}, {1, 1, 20}, {5, 4, 4}} {
		if got := pairedProcesses(c.count, c.processes); got != c.want {
			t.Errorf("count %d processes %d: got %d, want %d", c.count, c.processes, got, c.want)
		}
	}
}

func TestBenchPGOFlagValidation(t *testing.T) {
	benchCacheInTemp(t)
	root := fixture(t)
	cases := map[string][]string{
		"base-pgo without":     {"bench", "-C", root, "-base-pgo", "off", "./benchy"},
		"pgo with against":     {"bench", "-C", root, "-against", "HEAD", "-pgo", "off", "./benchy"},
		"missing profile file": {"bench", "-C", root, "-pgo", filepath.Join(t.TempDir(), "none.pgo"), "./benchy"},
	}
	for name, args := range cases {
		if code, _, _ := exec(t, args...); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

func TestResolvePGOKeywords(t *testing.T) {
	for _, v := range []string{"", "auto", "off"} {
		if got, err := resolvePGO(v); err != nil || got != v {
			t.Errorf("resolvePGO(%q) = %q, %v", v, got, err)
		}
	}
}
