//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func withMode(t *testing.T, m int32) {
	t.Helper()
	prev := forcedMode.Load()
	forcedMode.Store(m)
	t.Cleanup(func() { forcedMode.Store(prev) })
}

func readSet(tr Trace) []string {
	out := make([]string, 0, len(tr.Reads))
	for _, r := range tr.Reads {
		out = append(out, r.Op+" "+r.Path)
	}
	slices.Sort(out)
	return out
}

func minus(a, b []string) []string {
	var out []string
	for _, x := range a {
		if _, found := slices.BinarySearch(b, x); !found {
			out = append(out, x)
		}
	}
	return out
}

func moduleFixture(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	files := map[string]string{
		"go.mod":        "module example.test/m\n\ngo 1.21\n",
		"m.go":          "package m\n\nimport \"example.test/m/inner\"\n\nfunc F() int { return inner.G() }\n",
		"m_test.go":     "package m\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { _ = F() }\n",
		"inner/in.go":   "package inner\n\nfunc G() int { return 1 }\n",
		"inner/data.go": "package inner\n\nvar _ = 2\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runBoth(t *testing.T, dir string, roots []string, name string, args ...string) (ptrace, notify Trace) {
	t.Helper()
	for i, m := range []int32{modePtrace, modePtrace, modeNotify} {
		withMode(t, m)
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOCACHE="+t.TempDir(), "GOFLAGS=-mod=mod")
		tr, err := Run(cmd, roots)
		var exit *exec.ExitError
		if testing.Short() || (err != nil && !errors.As(err, &exit)) {
			t.Skipf("tracing unavailable: %v", err)
		}
		switch i {
		case 1:
			ptrace = tr
		case 2:
			notify = tr
		}
	}
	if testing.Short() || !lastNotify.Load() {
		t.Skip("user notification unavailable here")
	}
	return ptrace, notify
}

func TestTheNotificationTracerRecordsTheSameReadsAsTheTracerOfPtrace(t *testing.T) {
	dir := moduleFixture(t)
	ptrace, notify := runBoth(t, dir, []string{dir}, "go", "vet", "./...")
	if a, b := readSet(ptrace), readSet(notify); !slices.Equal(a, b) {
		t.Fatalf("read sets differ\nonly ptrace: %v\nonly notify: %v", minus(a, b), minus(b, a))
	}
	if ptrace.Complete != notify.Complete || ptrace.Privileged != notify.Privileged {
		t.Fatalf("complete/privileged differ: ptrace %v/%v notify %v/%v", ptrace.Complete, ptrace.Privileged, notify.Complete, notify.Privileged)
	}
	if len(notify.Reads) == 0 {
		t.Fatal("no reads recorded")
	}
}

func TestTheNotificationTracerMatchesPtraceOnTheReposNamedInTheEnvironment(t *testing.T) {
	repos := os.Getenv("SPAWNTRACE_DIFF_REPOS")
	if testing.Short() || repos == "" {
		t.Skip("SPAWNTRACE_DIFF_REPOS not set")
	}
	for _, dir := range strings.Fields(repos) {
		ptrace, notify := runBoth(t, dir, []string{dir}, "go", "vet", "./...")
		if a, b := readSet(ptrace), readSet(notify); !slices.Equal(a, b) {
			t.Fatalf("%s: read sets differ: ptrace %d reads, notify %d reads", dir, len(a), len(b))
		}
	}
}

func TestOneSupervisorServesFourTraceeThreadsRepeatedlyWithoutHanging(t *testing.T) {
	dir := fixture(t)
	withMode(t, modeNotify)
	prev := workerCount
	workerCount = func() int { return 1 }
	t.Cleanup(func() { workerCount = prev })
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	iterations := 300
	if testing.Short() {
		iterations = 20
	}
	done := make(chan error, 1)
	go func() {
		for range iterations {
			cmd := exec.Command(self)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), childEnv+"="+dir)
			tr, err := Run(cmd, []string{dir})
			if err != nil {
				done <- err
				return
			}
			if !tr.Complete || !has(tr, "open", filepath.Join(dir, "a.txt")) {
				done <- os.ErrInvalid
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(90 * time.Second):
		t.Fatal("a single supervisor hung serving several tracee threads")
	}
	if testing.Short() || !lastNotify.Load() {
		t.Skip("user notification unavailable here")
	}
}

func TestWithoutUserNotificationTheRunFallsBackToPtraceAndRecordsTheSameReads(t *testing.T) {
	dir := fixture(t)
	withMode(t, modeAuto)
	prev := notifyAvailable
	notifyAvailable = func() bool { return false }
	t.Cleanup(func() { notifyAvailable = prev })
	cmd := exec.Command("sh", "-c", "cat a.txt")
	tr, err := traced(t, dir, cmd)
	if err != nil || !tr.Complete || !has(tr, "open", filepath.Join(dir, "a.txt")) {
		t.Fatalf("err %v complete %v reads %v", err, tr.Complete, tr.Reads)
	}
	if lastNotify.Load() {
		t.Fatal("the run used user notification though it was reported unavailable")
	}
}

func TestSupervisorsNeverEndAThreadThatStartedAnotherChild(t *testing.T) {
	dir := fixture(t)
	withMode(t, modeNotify)
	var kids []*exec.Cmd
	for range 24 {
		cmd := exec.Command("sleep", "30")
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		started := make(chan error, 1)
		go func() { started <- cmd.Start() }()
		if err := <-started; err != nil {
			t.Fatal(err)
		}
		kids = append(kids, cmd)
	}
	t.Cleanup(func() {
		for _, k := range kids {
			_ = k.Process.Kill()
			_ = k.Wait()
		}
	})
	for range 30 {
		tr, err := traced(t, dir, exec.Command("sh", "-c", "cat a.txt"))
		if err != nil || !tr.Complete {
			t.Fatalf("err %v complete %v", err, tr.Complete)
		}
	}
	for _, k := range kids {
		if zombie(k.Process.Pid) {
			t.Fatal("a child started on a thread of this process was killed when a supervisor ended")
		}
	}
}

func TestPreferNamesTheTracerAndModeReportsTheOneTheLatestRunUsed(t *testing.T) {
	dir := fixture(t)
	t.Cleanup(func() { Prefer("") })
	Prefer("ptrace")
	if _, err := traced(t, dir, exec.Command("sh", "-c", "cat a.txt")); err != nil || Mode() != "ptrace" {
		t.Fatalf("forced ptrace: err %v mode %q", err, Mode())
	}
	Prefer("notify")
	if _, err := traced(t, dir, exec.Command("sh", "-c", "cat a.txt")); err != nil || Mode() != "notify" {
		t.Fatalf("forced notify: err %v mode %q", err, Mode())
	}
}
