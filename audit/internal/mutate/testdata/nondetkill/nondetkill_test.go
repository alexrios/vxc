package nondetkill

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
	if _, err := os.Stat(marker); err == nil {
		return
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Fatal("fails only the first mutated run")
}
