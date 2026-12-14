package prof

import (
	"path/filepath"
	"testing"
	"time"
)

const timeoutOutput = "=== RUN   TestA\n--- PASS: TestA (0.00s)\npanic: test timed out after 10m0s\n\trunning tests:\n\t\tTestSlow (10m0s)\n\t\tTestOther/sub (9m59s)\n\ngoroutine 1 [chan receive]:\n"

func TestRunningAtTimeoutListsTopLevelTests(t *testing.T) {
	got := runningAtTimeout(timeoutOutput)
	if len(got) != 2 || !got["TestSlow"] || !got["TestOther"] {
		t.Errorf("running = %v, want TestSlow and TestOther", got)
	}
	if runningAtTimeout("--- FAIL: TestA (0.00s)\n") != nil {
		t.Error("output without a timeout must report nil")
	}
}

func TestPackageTimeoutIsBlamedOnTheRunningTestOnly(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("testdata", "hangfixture"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := ProfileTests(t.Context(), Options{Root: root, Patterns: []string{"."}, Jobs: 1, NoAlloc: true, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if want := tp.Name != "TestStuck"; tp.Passed != want {
			t.Errorf("%s passed = %v, want %v", tp.Name, tp.Passed, want)
		}
	}
	if len(res.Tests) != 3 {
		t.Errorf("tests = %d, want 3", len(res.Tests))
	}
}

func TestDefaultTimeoutScalesUnderExactAllocation(t *testing.T) {
	if got := (Options{}).withDefaults().Timeout; got != nativeTimeout*exactTimeoutScale {
		t.Errorf("exact default = %v, want %v", got, nativeTimeout*exactTimeoutScale)
	}
	if got := (Options{NoAlloc: true}).withDefaults().Timeout; got != nativeTimeout {
		t.Errorf("no-alloc default = %v, want %v", got, nativeTimeout)
	}
	if got := (Options{Timeout: time.Minute}).withDefaults().Timeout; got != time.Minute {
		t.Errorf("explicit = %v, want 1m", got)
	}
}
