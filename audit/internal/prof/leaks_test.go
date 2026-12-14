package prof

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseLeakOutputReadsMarkersAndFlags(t *testing.T) {
	out := "=== RUN   TestLeaksGoroutine\n=== PAUSE TestPaused\n\nvxprof-leak TestLeaksGoroutine 1 0 2 3 \"fixture/leaky.TestLeaksGoroutine at leaky_test.go:6\"\n--- PASS: TestLeaksGoroutine (0.10s)\n\nvxprof-leak TestRetainsMegabyte 0 1048576 3 3 \"\"\n\nvxprof-leak TestPaused 0 0 3 3 \"\"\n"
	got := parseLeakOutput(out)
	want := []Leak{
		{Name: "TestLeaksGoroutine", Goroutines: 1, GoroutinesStart: 2, GoroutinesEnd: 3, TopCreator: "fixture/leaky.TestLeaksGoroutine at leaky_test.go:6", Flagged: true},
		{Name: "TestPaused", GoroutinesStart: 3, GoroutinesEnd: 3, Approx: true},
		{Name: "TestRetainsMegabyte", GoroutinesStart: 3, GoroutinesEnd: 3, RetainedBytes: 1 << 20, Retained: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseLeakOutput:\n got %+v\nwant %+v", got, want)
	}
}

func TestRetainedHeapWithNoGoroutineIsNotALeak(t *testing.T) {
	got := parseLeakOutput("vxprof-leak TestHeap 0 458752 1 1 \"\"\n")
	if len(got) != 1 || got[0].Flagged || !got[0].Retained {
		t.Errorf("no goroutine plus retained heap = %+v, want category retained and not flagged", got)
	}
}

func TestParseLeakOutputIgnoresSmallHeapGrowth(t *testing.T) {
	got := parseLeakOutput("vxprof-leak TestSmall 0 4096 1 1 \"\"\n")
	if len(got) != 1 || got[0].Flagged {
		t.Errorf("small growth flagged: %+v", got)
	}
}

func withoutLiveCounts(leaks []Leak) []Leak {
	out := slices.Clone(leaks)
	for i := range out {
		out[i].GoroutinesStart, out[i].GoroutinesEnd = 0, 0
	}
	return out
}

func TestProfileLeaksFlagsOnlyTheLeakyTests(t *testing.T) {
	root := fixtureRoot(t)
	first, err := ProfileLeaks(t.Context(), Options{Root: root, Patterns: []string{"./leaky"}})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Leak{}
	for _, l := range first {
		byName[l.Name] = l
	}
	if l := byName["TestLeaksGoroutine"]; l.Goroutines != 1 || !l.Flagged || l.TopCreator == "" {
		t.Errorf("TestLeaksGoroutine = %+v, want one leaked goroutine flagged with its creator", l)
	}
	if l := byName["TestRetainsMegabyte"]; l.RetainedBytes < 1<<20-64<<10 || l.RetainedBytes > 1<<20+64<<10 || l.Goroutines != 0 || l.Flagged || !l.Retained {
		t.Errorf("TestRetainsMegabyte = %+v, want about 1 MiB retained and flagged", l)
	}
	if l := byName["TestClean"]; l.Flagged || l.Goroutines != 0 {
		t.Errorf("TestClean = %+v, want clean", l)
	}
	if l := byName["TestTable/case_1"]; l.Goroutines != 1 || !l.Flagged || !strings.Contains(l.TopCreator, "table_test.go") {
		t.Errorf("TestTable/case_1 = %+v, want one leaked goroutine flagged under its own name", l)
	}
	if l := byName["TestTable/case_3"]; l.Goroutines != 0 || l.RetainedBytes < 1<<20-64<<10 || l.Flagged || !l.Retained {
		t.Errorf("TestTable/case_3 = %+v, want about 1 MiB retained under its own name", l)
	}
	for _, name := range []string{"TestCleanupStopsWorker", "TestSubtestsShareParentWorker", "TestSubtestsShareParentWorker/a", "TestSubtestsShareParentWorker/b"} {
		if l, ok := byName[name]; !ok || l.Flagged || l.Goroutines != 0 {
			t.Errorf("%s = %+v, want present and clean: its goroutines end in the test's own cleanup", name, l)
		}
	}
	for _, name := range []string{"TestTable", "TestTable/case_0", "TestTable/case_2", "TestTable/case_4"} {
		if l := byName[name]; l.Flagged || l.Retained || l.Goroutines != 0 || l.RetainedBytes != 0 {
			t.Errorf("%s = %+v, want clean", name, l)
		}
	}
	for _, l := range first {
		if l.GoroutinesStart < 1 || l.GoroutinesEnd < 1 {
			t.Errorf("%s: live goroutine counts = %d, %d, want at least the test goroutine", l.Name, l.GoroutinesStart, l.GoroutinesEnd)
		}
	}
	for run := range 4 {
		again, err := ProfileLeaks(t.Context(), Options{Root: root, Patterns: []string{"./leaky"}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(withoutLiveCounts(first), withoutLiveCounts(again)) {
			t.Fatalf("run %d differs:\n first %+v\n again %+v", run+2, first, again)
		}
	}
}
