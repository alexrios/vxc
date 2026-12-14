package retry

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestBackoff(t *testing.T) {
	cases := []struct {
		attempt int
		base    time.Duration
		want    time.Duration
	}{
		{0, time.Second, time.Second},
		{3, time.Second, 8 * time.Second},
		{10, time.Second, 30 * time.Second},
		{-4, time.Second, time.Second},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.attempt), func(t *testing.T) {
			if got := Backoff(tc.attempt, tc.base); got != tc.want {
				t.Errorf("Backoff(%d) = %v, want %v", tc.attempt, got, tc.want)
			}
		})
	}
}

func TestDoRetriesThenSucceeds(t *testing.T) {
	calls := 0
	var slept []time.Duration
	err := Do(5, time.Second, func(d time.Duration) { slept = append(slept, d) }, func() error {
		calls++
		if calls < 3 {
			return ErrTransient
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if calls != 3 || len(slept) != 2 || slept[1] != 2*time.Second {
		t.Errorf("calls=%d slept=%v", calls, slept)
	}
}

func TestDoStopsOnPermanent(t *testing.T) {
	boom := errors.New("boom")
	calls := 0
	err := Do(5, time.Second, noSleep, func() error {
		calls++
		return boom
	})
	if !errors.Is(err, boom) || calls != 1 {
		t.Errorf("err=%v calls=%d", err, calls)
	}
}

func TestDoGivesUp(t *testing.T) {
	err := Do(3, time.Second, noSleep, func() error { return ErrTransient })
	if !errors.Is(err, ErrTransient) {
		t.Errorf("err = %v, want ErrTransient", err)
	}
}

func TestIsRetryable(t *testing.T) {
	if !IsRetryable(fmt.Errorf("wrap: %w", ErrTransient)) {
		t.Error("wrapped transient error is not retryable")
	}
	if IsRetryable(errors.New("other")) {
		t.Error("plain error is retryable")
	}
}
