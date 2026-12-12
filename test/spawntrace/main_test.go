package spawntrace

import (
	"os"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	childEnv   = "SPAWNTRACE_TEST_CHILD"
	uringEnv   = "SPAWNTRACE_TEST_URING"
	uringSetup = 425
	emptyEnv   = "SPAWNTRACE_TEST_EMPTY"
)

func TestMain(m *testing.M) {
	Serve(os.Args)
	if os.Getenv(emptyEnv) != "" {
		var st unix.Stat_t
		_ = unix.Fstatat(0, "", &st, unix.AT_EMPTY_PATH)
		os.Exit(0)
	}
	if os.Getenv(uringEnv) != "" {
		_, _, _ = syscall.Syscall(uringSetup, 0, 0, 0)
		os.Exit(0)
	}
	if dir := os.Getenv(childEnv); dir != "" {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { _, _ = os.ReadFile(dir + "/a.txt") })
		}
		wg.Wait()
		os.Exit(0)
	}
	os.Exit(m.Run())
}
