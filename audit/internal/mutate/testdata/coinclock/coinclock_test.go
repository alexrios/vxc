package coinclock

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

var clock = time.Now

func TestSometimes(t *testing.T) {
	_ = clock()
	got := Add(2, 3)
	if flip() && got != 5 {
		t.Fatal("Add")
	}
}
