//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"os/exec"
	"testing"
	"time"
)

func TestARunKeepsItsExitWhileALaterRunReusesItsTracerThread(t *testing.T) {
	dir := fixture(t)
	for range 40 {
		cmd := exec.Command("sh", "-c", "cat a.txt >/dev/null")
		cmd.Dir = dir
		_, err := RunObserved(cmd, []string{dir}, func(int) {
			time.Sleep(20 * time.Millisecond)
			later := exec.Command("sh", "-c", "cat a.txt >/dev/null")
			later.Dir = dir
			_, _ = RunObserved(later, []string{dir}, nil)
		})
		if err != nil {
			t.Fatalf("a traced run lost its exit status to a tracer started later: %v", err)
		}
	}
}
