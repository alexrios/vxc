package ci

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
)

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

// DirKey is a short stable name of a directory path, for a per-checkout cache directory.
func DirKey(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:6])
}

func commandContext(ctx context.Context, opts Options, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = opts.Dir
	cmd.Env = opts.environ()
	return cmd
}

var errNoLinter = errors.New("vxlint not found: set -linter, VXLINT or put it on PATH")
