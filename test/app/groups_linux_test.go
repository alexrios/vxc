//go:build linux

package app_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/app"
)

var backgrounding = map[string]string{
	"go.mod": "module example.com/g\n\ngo 1.22\n",
	"g/g.go": "package g\n",
	"g/g_test.go": "package g\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"testing\"\n\t\"time\"\n)\n\n" +
		"func TestBackgrounds(t *testing.T) {\n\tcmd := exec.Command(\"/bin/sh\", \"-c\", \"sleep 300 & echo $! > \"+os.Getenv(\"PIDFILE\"))\n\tcmd.Env = []string{}\n\tif err := cmd.Run(); err != nil {\n\t\tt.Fatal(err)\n\t}\n\ttime.Sleep(time.Minute)\n}\n",
}

func backgroundingRepo(t *testing.T) string {
	t.Helper()
	env(t)
	dir := t.TempDir()
	write(t, dir, backgrounding)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	write(t, dir, map[string]string{"g/g.go": "package g\n\nconst Changed = 1\n"})
	return dir
}

func groupOf(t *testing.T, pid int) int {
	t.Helper()
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	fields := strings.Fields(s[strings.LastIndexByte(s, ')')+2:])
	pgid, _ := strconv.Atoi(fields[2])
	return pgid
}

func TestAProcessGroupIsReportedForEachTestBinaryAndHoldsWhatTheTestStarted(t *testing.T) {
	dir := backgroundingRepo(t)
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("PIDFILE", pidfile)
	var mu sync.Mutex
	var groups []int
	ctx, cancel := context.WithCancel(app.WithProcessGroups(t.Context(), func(pgid int) {
		mu.Lock()
		groups = append(groups, pgid)
		mu.Unlock()
	}))
	defer cancel()
	done := make(chan int, 1)
	go func() {
		done <- app.Test(ctx, dir, []string{"-since", "HEAD", "-cache", t.TempDir()}, new(strings.Builder), new(strings.Builder))
	}()
	var sleeper int
	for range 400 {
		if b, err := os.ReadFile(pidfile); err == nil && len(b) > 1 {
			sleeper, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sleeper == 0 {
		cancel()
		t.Fatal("the test never started its process")
	}
	t.Cleanup(func() { killPID(sleeper) })
	got := groupOf(t, sleeper)
	var reported []int
	for range 100 {
		mu.Lock()
		reported = append(reported[:0], groups...)
		mu.Unlock()
		if slices.Contains(reported, got) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(-got, syscall.SIGKILL)
	for range 100 {
		if !alive(sleeper) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if alive(sleeper) {
		t.Error("killing the reported group left the background process alive")
	}
	cancel()
	<-done
	if !slices.Contains(reported, got) {
		t.Errorf("reported groups %v, the background process is in group %d", reported, got)
	}
	if got == syscall.Getpgrp() {
		t.Errorf("the background process is in the caller's group %d", got)
	}
}

func TestNoProcessGroupIsSetUnlessAskedFor(t *testing.T) {
	dir := backgroundingRepo(t)
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("PIDFILE", pidfile)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		done <- app.Test(ctx, dir, []string{"-since", "HEAD", "-cache", t.TempDir()}, new(strings.Builder), new(strings.Builder))
	}()
	var sleeper int
	for range 400 {
		if b, err := os.ReadFile(pidfile); err == nil && len(b) > 1 {
			sleeper, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sleeper == 0 {
		cancel()
		t.Fatal("the test never started its process")
	}
	t.Cleanup(func() { killPID(sleeper) })
	got := groupOf(t, sleeper)
	cancel()
	<-done
	if got != syscall.Getpgrp() {
		t.Errorf("the background process is in group %d, not the caller's %d", got, syscall.Getpgrp())
	}
}
