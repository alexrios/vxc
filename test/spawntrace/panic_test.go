//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func liveWith(marker string) []string {
	var found []string
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil || !bytes.Contains(cmdline, []byte(marker)) {
			continue
		}
		stat, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if i := bytes.LastIndexByte(stat, ')'); i >= 0 && len(stat) > i+2 && stat[i+2] != 'Z' {
			found = append(found, e.Name()+":"+string(stat[i+2]))
		}
	}
	return found
}

func TestATracerPanicKillsTheTreeAndReturnsAPanicErrorAtOnce(t *testing.T) {
	dir := fixture(t)
	marker := "600." + strconv.FormatInt(time.Now().UnixNano(), 10)
	afterAttach = func() { panic("injected tracer panic") }
	defer func() { afterAttach = nil }()
	cmd := exec.Command("sh", "-c", "sleep "+marker+" & sleep "+marker+"1 & wait")
	cmd.Dir = dir
	start := time.Now()
	_, err := Run(cmd, []string{dir})
	if errors.Is(err, ErrUnsupported) || testing.Short() {
		t.Skip("ptrace unavailable here")
	}
	var pe *PanicError
	if !errors.As(err, &pe) || !strings.Contains(pe.Error(), "injected tracer panic") {
		t.Fatalf("err %v, want a PanicError naming the panic", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the run took %v after a tracer panic, want under a second", took)
	}
	deadline := time.Now().Add(time.Second)
	for {
		left := liveWith(marker)
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("processes left after a tracer panic: %v", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAPanickedTracerStillKeepsItsThreadUntilTheRunIsWaitedFor(t *testing.T) {
	dir := fixture(t)
	defer disabled.Store(false)
	for range 20 {
		disabled.Store(false)
		afterAttach = func() { panic("boom") }
		cmd := exec.Command("sh", "-c", "cat a.txt >/dev/null")
		cmd.Dir = dir
		_, err := Run(cmd, []string{dir})
		afterAttach = nil
		var pe *PanicError
		if !errors.As(err, &pe) {
			t.Fatalf("err %v, want a PanicError", err)
		}
	}
	disabled.Store(false)
	cmd := exec.Command("sh", "-c", "cat a.txt >/dev/null")
	cmd.Dir = dir
	tr, err := Run(cmd, []string{dir})
	if err != nil || !tr.Complete {
		t.Fatalf("a run after the panics: err %v complete %v", err, tr.Complete)
	}
}
