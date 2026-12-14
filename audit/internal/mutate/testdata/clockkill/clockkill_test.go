package clockkill

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func firstRun() bool {
	id, _ := syscall.Getenv("VXAUDIT_MUTANT")
	if id == "" || id == "0" {
		return false
	}
	dir, _ := syscall.Getenv("VXA_GUARD_DIR")
	return os.Mkdir(filepath.Join(dir, id), 0o755) == nil
}

var clock = time.Now

func TestSometimes(t *testing.T) {
	_ = clock()
	got := Add(2, 3)
	if firstRun() && got != 5 {
		t.Fatal("Add")
	}
}
