package contend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func hold(t *testing.T, onCollision func()) {
	if id := os.Getenv("VXAUDIT_MUTANT"); id == "" || id == "0" {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.Getenv("VXA_GUARD_DIR"), "busy"), os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		onCollision()
		return
	}
	f.Close()
	defer os.Remove(f.Name())
	for end := time.Now().Add(60 * time.Millisecond); time.Now().Before(end); {
	}
}

func TestAdd(t *testing.T) {
	hold(t, func() { t.Fatal("deadline exceeded: another run is active") })
	if Add(2, 3) != 5 {
		t.Fatal("Add")
	}
}

func TestLoose(t *testing.T) {
	hold(t, func() { t.Fatal("deadline exceeded: another run is active") })
	_ = Loose(1)
}

func TestSteady(t *testing.T) {
	hold(t, func() {
		for {
		}
	})
	_ = Steady(1)
}
