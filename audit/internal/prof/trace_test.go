package prof

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestTraceWindowsMatchTheTestsOwnDuration(t *testing.T) {
	res, err := Trace(t.Context(), TraceOptions{Root: fixtureRoot(t), Patterns: []string{"./sleepy"}, Dir: t.TempDir(), Env: os.Environ(), Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	pt := res.Packages[0]
	if len(pt.Missing) != 0 || len(pt.Tests) != 2 {
		t.Fatalf("windows = %+v, missing %v", pt.Tests, pt.Missing)
	}
	want := map[string]time.Duration{"TestNap": 120 * time.Millisecond, "TestShortNap": 40 * time.Millisecond}
	for _, w := range pt.Tests {
		got := w.End - w.Start
		if got < want[w.Name] || got > want[w.Name]+500*time.Millisecond {
			t.Errorf("%s window = %v, want at least %v and within 500ms of it", w.Name, got, want[w.Name])
		}
	}
	if pt.Tests[0].End > pt.Tests[1].Start {
		t.Errorf("windows overlap although the tests ran one after another: %+v", pt.Tests)
	}
}

func TestReadWindowsMarksFailedTestsAndSkipsSubtests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.txt")
	if err := os.WriteFile(path, []byte("TestB 500 900 1\nTestA 100 400 0\nTestA/sub 120 200 0\nbroken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ws, err := readWindows(path, failedTests("--- FAIL: TestB (0.00s)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 2 || ws[0].Name != "TestA" || ws[1].Name != "TestB" || ws[0].Passed != true || ws[1].Passed || ws[1].GCCycles != 1 || ws[1].End-ws[1].Start != 400 {
		t.Fatalf("windows = %+v", ws)
	}
}

func TestTraceWritesNativeTraceAndWindowForEveryTest(t *testing.T) {
	root := fixtureRoot(t)
	res, err := Trace(t.Context(), TraceOptions{Root: root, Patterns: []string{"./allocs"}, Dir: t.TempDir(), Timeout: time.Minute, Env: os.Environ(), Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 1 {
		t.Fatalf("packages = %d, want 1", len(res.Packages))
	}
	pt := res.Packages[0]
	if len(pt.Missing) != 0 {
		t.Errorf("tests without a window: %v", pt.Missing)
	}
	if len(pt.Tests) == 0 {
		t.Fatal("no test windows")
	}
	for _, w := range pt.Tests {
		if w.End < w.Start {
			t.Errorf("%s window ends before it starts: %+v", w.Name, w)
		}
	}
	out, err := exec.CommandContext(t.Context(), "go", "tool", "trace", "-d=parsed", pt.File).CombinedOutput()
	if err != nil {
		t.Fatalf("go tool trace -d=parsed: %v\n%s", err, out)
	}
	got := make([]string, 0, len(pt.Tests))
	for _, w := range pt.Tests {
		got = append(got, w.Name)
	}
	want := []string{"TestAlloc16MiB", "TestAlloc4MiB", "TestNoAlloc", "TestParallelTop"}
	if !slices.Equal(slices.Sorted(slices.Values(got)), want) {
		t.Errorf("windows = %v, want %v", got, want)
	}
}

func TestTraceResolvesImportPathsThroughGoList(t *testing.T) {
	res, err := Trace(t.Context(), TraceOptions{Root: fixtureRoot(t), Patterns: []string{"fixture/allocs"}, Dir: t.TempDir(), Env: os.Environ(), Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 1 || res.Packages[0].Package != "fixture/allocs" || len(res.Packages[0].Tests) != 4 || len(res.Packages[0].Missing) != 0 {
		t.Fatalf("result = %+v", res)
	}
}
