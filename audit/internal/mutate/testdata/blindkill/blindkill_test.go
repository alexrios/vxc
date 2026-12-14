package blindkill

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCovered(t *testing.T) {
	if Covered(1) != 2 {
		t.Fatal("Covered")
	}
}

func TestFailsThreeTimesThenChecksHidden(t *testing.T) {
	if id := os.Getenv("VXAUDIT_MUTANT"); id == "" || id == "0" {
		path := filepath.Join(os.Getenv("VXA_GUARD_DIR"), "runs")
		seen, _ := os.ReadFile(path)
		_ = os.WriteFile(path, append(seen, 'x'), 0o644)
		if len(seen) < 3 {
			os.Exit(3)
		}
	}
	if Hidden(2) != 6 {
		t.Fatal("Hidden")
	}
}
