package mutate

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestRunCommandKillsProcessGroupOnTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process groups are unix only")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh missing")
	}
	res := runCommand(context.Background(), t.TempDir(), childEnv(nil), 200*time.Millisecond, "sh", "-c", "sleep 30 & sleep 30")
	if !res.TimedOut {
		t.Fatalf("TimedOut = false, err %v", res.Err)
	}
	if res.Wall > time.Second {
		t.Errorf("wall = %s, want about the 200ms timeout", res.Wall)
	}
}
