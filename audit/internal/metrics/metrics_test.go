package metrics

import (
	"errors"
	"runtime"
	"testing"
	"time"
)

func TestMeasureReturnsItemsAndWallTime(t *testing.T) {
	pass, err := Measure(nil, "work", func() (int, error) {
		time.Sleep(20 * time.Millisecond)
		return 7, nil
	})
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if pass.Name != "work" || pass.Items != 7 {
		t.Fatalf("pass = %+v, want name work and 7 items", pass)
	}
	if pass.WallMS < 20 {
		t.Errorf("WallMS = %d, want at least 20", pass.WallMS)
	}
}

func TestMeasureKeepsCostAndWrapsError(t *testing.T) {
	boom := errors.New("boom")
	pass, err := Measure(nil, "failing", func() (int, error) {
		return 3, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap boom", err)
	}
	if pass.Name != "failing" || pass.Items != 3 {
		t.Errorf("pass = %+v, want name failing and 3 items", pass)
	}
}

func TestMeasureCountsCPUOfBusyWork(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("rusage is read on linux only")
	}
	pass, err := Measure(nil, "spin", func() (int, error) {
		deadline := time.Now().Add(50 * time.Millisecond)
		for time.Now().Before(deadline) {
		}
		return 0, nil
	})
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if pass.CPUMS <= 0 {
		t.Errorf("CPUMS = %d, want more than 0 for 50 ms of busy work", pass.CPUMS)
	}
	if pass.MaxRSSKiB <= 0 {
		t.Errorf("MaxRSSKiB = %d, want more than 0", pass.MaxRSSKiB)
	}
}
