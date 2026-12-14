package parlight

import (
	"runtime"
	"syscall"
	"testing"
	"time"
)

func cpu() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_THREAD, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func TestOneThread(t *testing.T) {
	runtime.LockOSThread()
	for base := cpu(); cpu()-base < 300*time.Millisecond; {
	}
	_ = Work(1)
}
