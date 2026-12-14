package flakecover

import (
	"testing"
	"time"
)

func TestMissesItsDeadline(t *testing.T) {
	start := time.Now()
	_ = Add(1, 2)
	if time.Since(start) < time.Hour {
		t.Fatal("deadline exceeded")
	}
}

func TestOther(t *testing.T) {
	if Other(2) != 6 {
		t.Fatal("Other")
	}
}
