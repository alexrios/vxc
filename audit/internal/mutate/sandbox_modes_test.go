package mutate

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func eachSandbox(t *testing.T, run func(t *testing.T)) {
	t.Helper()
	t.Run("overlay", run)
	t.Run("copy", func(t *testing.T) {
		forceCopy = true
		defer func() { forceCopy = false }()
		run(t)
	})
}

func TestACompiledTestBinaryIsSandboxedAndAToolIsNot(t *testing.T) {
	dir := t.TempDir()
	forceCopy = true
	defer func() { forceCopy = false }()
	ctx, closeSandbox, err := withSandbox(t.Context(), dir, false, func(string) {})
	if err != nil {
		t.Skipf("no sandbox here: %v", err)
	}
	defer closeSandbox()
	abs, err := exec.LookPath("pwd")
	if err != nil {
		t.Skip("no pwd")
	}
	tool := runCommand(ctx, dir, childEnv(nil), 0, abs)
	boxed := runBinary(ctx, dir, childEnv(nil), 0, abs)
	if tool.Err != nil || boxed.Err != nil {
		t.Fatalf("tool=%v boxed=%v", tool.Err, boxed.Err)
	}
	if got := strings.TrimSpace(string(tool.Out)); got != resolved(t, dir) {
		t.Fatalf("a tool run from an absolute path must stay in its directory: %s", got)
	}
	if got := strings.TrimSpace(string(boxed.Out)); got == resolved(t, dir) {
		t.Fatalf("a test binary must run in a sandbox lane, ran in %s", got)
	}
}

func resolved(t *testing.T, dir string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
