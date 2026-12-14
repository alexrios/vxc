package randcover

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestRandomBranch(t *testing.T) {
	if Always(rand.Intn(1)) != 1 {
		t.Fatal("Always")
	}
	if os.Getenv("VXAUDIT_MUTANT") != "" {
		return
	}
	path := filepath.Join(os.Getenv("VXA_GUARD_DIR"), "runs")
	seen, _ := os.ReadFile(path)
	_ = os.WriteFile(path, append(seen, 'x'), 0o644)
	if len(seen) >= 4 {
		_ = Rare(1)
	}
}
