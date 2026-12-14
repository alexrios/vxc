//go:build unix

package procgroup_test

import (
	"bufio"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/procgroup"
)

func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func TestIsolateKillsBlockedDescendantsOnTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 300 & echo $!; wait")
	procgroup.Isolate(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("child pid %q: %v", line, err)
	}
	parent := cmd.Process.Pid
	start := time.Now()
	_ = cmd.Wait()
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("wait blocked %v after cancel", d)
	}
	deadline := time.Now().Add(3 * time.Second)
	for (alive(child) || alive(parent)) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(child) {
		_ = syscall.Kill(child, syscall.SIGKILL)
		t.Fatalf("descendant %d survived cancel", child)
	}
}
