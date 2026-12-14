package mutate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestConcurrencyNamedReadsCamelCaseWords(t *testing.T) {
	cases := map[string]bool{
		"TestEntryReentrantLoggingDeadlock":  true,
		"TestLoggingRace":                    true,
		"Test_MockReturnAndCalledConcurrent": true,
		"TestTLSRoundTripperRaces":           true,
		"TestTraceOutput":                    false,
		"TestEmbraceGrace":                   false,
		"TestBlockedWriter":                  false,
		"TestClockSkew":                      false,
		"TestOpenMetricsStreaming":           false,
	}
	for name, want := range cases {
		if got := concurrencyNamed(name); got != want {
			t.Errorf("concurrencyNamed(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestConcurrentTestsFindsNamedAndGoroutineWithLockTests(t *testing.T) {
	dir := t.TempDir()
	src := `package p

import (
	"sync"
	"testing"
)

func fanOut(f func()) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); f() }()
	wg.Wait()
}

func TestStressesTheCache(t *testing.T) { fanOut(func() {}) }

func TestStreaming(t *testing.T) {
	done := make(chan struct{})
	go func() { close(done) }()
	<-done
}

func TestPlain(t *testing.T) {}

func TestRaceOnRegister(t *testing.T) {}
`
	if err := os.WriteFile(filepath.Join(dir, "p_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got := concurrentTests(dir, []string{"p_test.go"})
	if got["TestStressesTheCache"] != "it starts goroutines and takes locks" || got["TestRaceOnRegister"] != "its name says so" {
		t.Errorf("concurrent = %v", got)
	}
	if _, ok := got["TestStreaming"]; ok {
		t.Errorf("a goroutine and a channel without a lock is not a concurrency test: %v", got)
	}
	if _, ok := got["TestPlain"]; ok {
		t.Errorf("TestPlain flagged: %v", got)
	}
}

func TestPinKeepsConcurrencyTestWithoutAFixCommit(t *testing.T) {
	t.Setenv("GOWORK", "off")
	dir := fixtureRepo(t)
	writeFixture(t, dir, "fx_test.go", testFile("TestAFirst", "TestRegression", "TestNextRace"))
	gitRun(t, dir, "add", ".")
	gitCommit(t, dir, "test: stress Next")
	pkgs, err := golist.Load(t.Context(), dir, []string{"./..."})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	pinned := pruneFixture(t, dir, pkgs, 1000)
	if removedNames(pinned)["TestNextRace"] {
		t.Fatalf("TestNextRace removed with pinning: %+v", pinned.Removed)
	}
	var found bool
	for _, p := range pinned.Pinned {
		if p.Name == "TestNextRace" {
			found = p.Commit == "" && p.Subject == concurrencyPinReason+"its name says so"
		}
	}
	if !found {
		t.Fatalf("Pinned = %+v, want TestNextRace pinned for concurrency", pinned.Pinned)
	}
	if unpinned := pruneFixture(t, dir, pkgs, 0); !removedNames(unpinned)["TestNextRace"] {
		t.Fatalf("TestNextRace kept without pinning: %+v", unpinned.Removed)
	}
}

func TestConcurrencyPinReleasesATestAboveTheCostBound(t *testing.T) {
	conc := map[string]string{"TestFastRace": "its name says so", "TestStressRaces": "its name says so"}
	if _, ok := concurrencyPin(conc, report.TestResult{Name: "TestFastRace", WallMS: maxConcurrencyPinMS}); !ok {
		t.Error("a test at the bound must stay pinned")
	}
	if _, ok := concurrencyPin(conc, report.TestResult{Name: "TestStressRaces", WallMS: maxConcurrencyPinMS + 1}); ok {
		t.Error("a test above the bound must be released")
	}
	if _, ok := concurrencyPin(conc, report.TestResult{Name: "TestPlain", WallMS: 1}); ok {
		t.Error("a test that is not a concurrency test must not be pinned")
	}
}
