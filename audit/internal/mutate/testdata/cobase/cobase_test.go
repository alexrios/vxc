package cobase

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func exclusive(t *testing.T) {
	t.Helper()
	if os.Getenv("VXAUDIT_MUTANT") != "" && os.Getenv("VXAUDIT_MUTANT") != "0" {
		return
	}
	lock := filepath.Join(os.Getenv("VXA_GUARD_DIR"), "lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal("deadline exceeded: another run is active")
	}
	f.Close()
	time.Sleep(400 * time.Millisecond)
	os.Remove(lock)
}

func TestAddFirst(t *testing.T) {
	exclusive(t)
	if Add(1, 2) != 3 {
		t.Fatal("Add")
	}
}

func TestAddSecond(t *testing.T) {
	exclusive(t)
	if Add(2, 2) != 4 {
		t.Fatal("Add")
	}
}
