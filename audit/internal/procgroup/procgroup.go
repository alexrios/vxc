package procgroup

import (
	"os/exec"
	"time"
)

const waitDelay = 2 * time.Second

// Isolate puts cmd in its own process group so cancellation kills the command and every descendant.
func Isolate(cmd *exec.Cmd) {
	isolate(cmd)
	cmd.WaitDelay = waitDelay
}
