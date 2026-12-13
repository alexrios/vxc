package spawntrace

import (
	"os"
	"os/exec"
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
	stormEnv   = "SPAWNTRACE_TEST_STORM"
	reexecEnv  = "SPAWNTRACE_TEST_REEXEC"

	stormStatCalls = 3000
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
	if dir := os.Getenv(stormEnv); dir != "" {
		for range stormStatCalls {
			_, _ = os.Stat(dir + "/a.txt")
		}
		c := exec.Command("cat", dir+"/a.txt")
		_ = c.Run()
		os.Exit(0)
	}
	if dir := os.Getenv(reexecEnv); dir != "" {
		_ = syscall.Exec("/bin/true", []string{"true"}, os.Environ())
		os.Exit(1)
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
