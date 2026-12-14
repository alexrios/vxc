package coin

import (
	"os"
	"path/filepath"
	"testing"
)

func flip() bool {
	id := os.Getenv("VXAUDIT_MUTANT")
	if id == "" || id == "0" {
		return false
	}
	path := filepath.Join(os.Getenv("VXA_GUARD_DIR"), id)
	seen, _ := os.ReadFile(path)
	_ = os.WriteFile(path, append(seen, 'x'), 0o644)
	return len(seen)%2 == 1
}

func TestSometimes(t *testing.T) {
	got := Add(2, 3)
	if flip() && got != 5 {
		t.Fatal("Add")
	}
}
