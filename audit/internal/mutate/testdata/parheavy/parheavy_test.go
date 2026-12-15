package parheavy

import (
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

func cpu() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_THREAD, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func TestSpreadsOverEveryCPU(t *testing.T) {
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			runtime.LockOSThread()
			for base := cpu(); cpu()-base < 300*time.Millisecond; {
			}
		})
	}
	wg.Wait()
	_ = Work(1)
}
