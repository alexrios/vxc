package sleep

import (
	"testing"
	tm "time"
)

func TestAliasedSleep(t *testing.T) {
	tm.Sleep(10 * tm.Millisecond)
	t.Error("x")
}

func TestNoSleep(t *testing.T) {
	d := 10 * tm.Millisecond
	if d <= 0 {
		t.Error("x")
	}
}
