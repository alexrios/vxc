package breaking_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const fakeGolangci = `#!/bin/sh
case "$1" in
--version) echo "golangci-lint has version 2.15.0 built with go1.27.3" ;;
run)
	sleep 300 &
	echo "$$ $!" > "$FAKE_PIDS.tmp" && mv "$FAKE_PIDS.tmp" "$FAKE_PIDS"
	wait
	;;
esac
`

func gone(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	state := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	return len(state) > 0 && (state[0] == "Z" || state[0] == "X")
}

func allGone(pids ...int) bool {
	for _, pid := range pids {
		if !gone(pid) {
			return false
		}
	}
	return true
}

func TestInterruptStopsTheDelegatedLinter(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc")
	}
	notified := make(chan os.Signal, 1)
	signal.Notify(notified, syscall.SIGINT, syscall.SIGTERM)
	t.Cleanup(func() { signal.Stop(notified) })
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(fakeGolangci), 0o755); err != nil {
				t.Fatal(err)
			}
			dir := materialize(t, map[string]string{"go.mod": goMod, "m.go": "package m\n", ".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable:\n    - swaggo\n    - gofumpt\n  settings:\n    gofumpt:\n      extra:\n        unknown-rule: true\n"})
			pids := filepath.Join(t.TempDir(), "pids")
			cmd := exec.CommandContext(t.Context(), binary, "-no-cache", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_PIDS="+pids, "XDG_CACHE_HOME="+t.TempDir())
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			var linter, sleeper int
			for range 200 {
				if b, err := os.ReadFile(pids); err == nil {
					f := strings.Fields(string(b))
					linter, _ = strconv.Atoi(f[0])
					sleeper, _ = strconv.Atoi(f[1])
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			if linter == 0 {
				_ = cmd.Process.Kill()
				t.Fatal("the delegated linter never started")
			}
			t.Cleanup(func() { _ = syscall.Kill(linter, syscall.SIGKILL); _ = syscall.Kill(sleeper, syscall.SIGKILL) })
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			reaped := false
			for deadline := time.Now().Add(10 * time.Second); !reaped && time.Now().Before(deadline); {
				if reaped = allGone(linter, sleeper); !reaped {
					time.Sleep(20 * time.Millisecond)
				}
			}
			if !reaped {
				t.Errorf("delegated linter %d or its child %d outlived vxlint after %v", linter, sleeper, sig)
			}
			left, _ := filepath.Glob(filepath.Join(dir, ".vxlint-delegate-*"))
			if len(left) > 0 {
				t.Errorf("temporary configs left beside the config: %v", left)
			}
		})
	}
}
