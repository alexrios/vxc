package nondetkill2

import (
	"os"
	"path/filepath"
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
	if Double(2) == 4 || os.Getenv("VXAUDIT_MUTANT") == "0" {
		return
	}
	marker := filepath.Join(os.Getenv("NONDETKILL_DIR"), "seen-"+os.Getenv("VXAUDIT_MUTANT"))
	seen, _ := os.ReadFile(marker)
	if len(seen) >= 2 {
		return
	}
	if err := os.WriteFile(marker, append(seen, 'x'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Fatal("fails only the first two mutated runs")
}
