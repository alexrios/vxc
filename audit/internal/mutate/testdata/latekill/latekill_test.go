package latekill

import (
	"testing"
	"time"
)

var warm bool

func TestTouch(t *testing.T) {
	Double(1)
}

func TestWarmup(t *testing.T) {
	Double(-1)
	warm = true
}

func TestLate(t *testing.T) {
	Double(-1)
	time.Sleep(time.Nanosecond)
	if !warm {
		t.Skip("needs the warmup test before it")
	}
	if Double(2) != 4 {
		t.Fatal("double broke")
	}
}
