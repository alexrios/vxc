package starve

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func cpu() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func TestWork(t *testing.T) {
	start := time.Now()
	if id := os.Getenv("VXAUDIT_MUTANT"); id != "" && id != "0" {
		for base := cpu(); cpu()-base < 100*time.Millisecond; {
		}
		if time.Since(start) > 2500*time.Millisecond {
			_ = os.WriteFile(filepath.Join(os.Getenv("VXA_GUARD_DIR"), "slow"), nil, 0o644)
			t.Fatal("starved")
		}
	}
	_ = Work(1)
	_ = Other(1)
}
