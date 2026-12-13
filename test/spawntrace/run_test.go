//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func fixture(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"a.txt": "a\n", "sub/b.txt": "b\n", "script.sh": "#!/bin/sh\ncat a.txt\n"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func traced(t *testing.T, dir string, cmd *exec.Cmd) (Trace, error) {
	t.Helper()
	cmd.Dir = dir
	tr, err := Run(cmd, []string{dir})
	if testing.Short() || errors.Is(err, ErrUnsupported) {
		t.Skip("ptrace unavailable here")
	}
	return tr, err
}

func tracedExact(t *testing.T, dir string, cmd *exec.Cmd) (Trace, error) {
	t.Helper()
	cmd.Dir = dir
	tr, err := RunExact(cmd, []string{dir}, nil)
	if testing.Short() || errors.Is(err, ErrUnsupported) {
		t.Skip("ptrace unavailable here")
	}
	return tr, err
}

func noNewPrivs(t *testing.T, out string) string {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if v, ok := strings.CutPrefix(line, "NoNewPrivs:"); ok {
			return strings.TrimSpace(v)
		}
	}
	t.Fatalf("no NoNewPrivs line in %q", out)
	return ""
}

func has(tr Trace, op, path string) bool {
	return slices.Contains(tr.Reads, Read{Op: op, Path: path})
}

func TestRunListsTheFilesTheCommandAndItsChildrenRead(t *testing.T) {
	dir := fixture(t)
	var out bytes.Buffer
	cmd := exec.Command("sh", "-c", "cat a.txt; test -e missing; sh -c 'cat sub/b.txt'; ./script.sh >/dev/null; echo x > written.txt")
	cmd.Stdout = &out
	tr, err := traced(t, dir, cmd)
	if err != nil || !tr.Complete {
		t.Fatalf("err %v complete %v", err, tr.Complete)
	}
	if out.String() != "a\nb\n" {
		t.Fatalf("stdout reached the caller changed: %q", out.String())
	}
	for _, want := range []Read{
		{"open", dir + "/a.txt"}, {"stat", dir + "/missing"}, {"open", dir + "/sub/b.txt"}, {"open", dir + "/script.sh"},
	} {
		if !has(tr, want.Op, want.Path) {
			t.Errorf("missing %v in %v", want, tr.Reads)
		}
	}
	if has(tr, "open", dir+"/written.txt") {
		t.Errorf("a write-only open is not a read: %v", tr.Reads)
	}
	for _, r := range tr.Reads {
		if r.Path != dir && len(r.Path) <= len(dir) {
			t.Errorf("read outside the root: %v", r)
		}
	}
}

func TestRunKeepsTheExitErrorAndTheReads(t *testing.T) {
	dir := fixture(t)
	tr, err := traced(t, dir, exec.Command("sh", "-c", "cat a.txt; exit 3"))
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("err %v", err)
	}
	if !tr.Complete || !has(tr, "open", dir+"/a.txt") {
		t.Fatalf("reads %v complete %v", tr.Reads, tr.Complete)
	}
}

func TestRunTracesEveryThreadOfAMultiThreadedProgram(t *testing.T) {
	dir := fixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childEnv+"="+dir)
	tr, err := traced(t, dir, cmd)
	if err != nil || !tr.Complete || !has(tr, "open", dir+"/a.txt") {
		t.Fatalf("err %v complete %v reads %v", err, tr.Complete, tr.Reads)
	}
}

func TestRunDoesNotRunTheCommandWhenTracingIsNotArmed(t *testing.T) {
	armed.Store(false)
	defer armed.Store(true)
	dir := fixture(t)
	marker := filepath.Join(dir, "ran")
	_, err := Run(exec.Command("sh", "-c", "touch "+marker), []string{dir})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran")
	}
}

func TestFilterTracesEveryCallOfTheTableAndNothingElse(t *testing.T) {
	f := buildFilter()
	if got, want := len(f), len(calls)+6; got != want {
		t.Fatalf("filter has %d instructions, want %d", got, want)
	}
	if f[len(f)-1].K != 0x7ff00000 || f[len(f)-2].K != 0x7fff0000 {
		t.Fatalf("filter does not end in allow then trace: %+v", f[len(f)-2:])
	}
}

func TestRunDoesNotRunTheCommandOnceTracingIsDisabled(t *testing.T) {
	disabled.Store(true)
	defer disabled.Store(false)
	marker := filepath.Join(fixture(t), "ran")
	if _, err := Run(exec.Command("sh", "-c", "touch "+marker), nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran")
	}
}

func TestTraceReturnsItsThreadToTheScheduler(t *testing.T) {
	sleeper := exec.Command("sleep", "60")
	sleeper.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		err := sleeper.Start()
		runtime.UnlockOSThread()
		attached, done := make(chan error, 1), make(chan result, 1)
		trace(0, 0, nil, false, false, nil, attached, make(chan struct{}), make(chan struct{}), done, func() {})
		started <- err
	}()
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = sleeper.Process.Kill()
		_ = sleeper.Wait()
	}()
	for range 20 {
		cmd := exec.Command("true")
		if _, err := Run(cmd, nil); errors.Is(err, ErrUnsupported) {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	if !running(t, sleeper.Process.Pid) {
		t.Fatal("a child started from the tracer's thread died with it")
	}
}

func running(t *testing.T, pid int) bool {
	t.Helper()
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	state := b[bytes.LastIndexByte(b, ')')+2]
	return state != 'Z' && state != 'X'
}

func setuidHelper(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"fusermount3", "fusermount", "passwd", "su", "mount", "umount", "chsh", "newgrp", "sudo", "ping"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			return path
		}
	}
	return ""
}

func TestRunGivesUpOnAPrivilegedExecSoTheCallerRunsItUntraced(t *testing.T) {
	helper := setuidHelper(t)
	if testing.Short() || helper == "" {
		t.Skip("no setuid helper on this runner")
	}
	dir := fixture(t)
	marker := filepath.Join(dir, "after")
	cmd := exec.Command("sh", "-c", `"$0" -V >/dev/null 2>&1; touch "`+marker+`"`, helper)
	tr, err := traced(t, dir, cmd)
	if tr.Complete {
		t.Fatalf("a trace that ran a setuid helper without its privilege must not be complete: err %v", err)
	}
	if err == nil {
		t.Fatal("the traced command ran on after the privileged exec")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command went past the privileged exec")
	}
}

func TestRunKeepsTracingAnExecOfAnOrdinaryBinary(t *testing.T) {
	dir := fixture(t)
	tr, err := traced(t, dir, exec.Command("sh", "-c", "/bin/true; cat a.txt >/dev/null"))
	if err != nil || !tr.Complete || !has(tr, "open", dir+"/a.txt") {
		t.Fatalf("err %v complete %v reads %v", err, tr.Complete, tr.Reads)
	}
}

func TestElevatesFlagsOnlyFilesThatGainPrivilege(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	if elevates(plain) || elevates(plain+".missing") {
		t.Fatal("an ordinary or missing file does not elevate")
	}
	if err := os.Chmod(plain, 0o700|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	if !elevates(plain) {
		t.Fatal("a setuid file elevates")
	}
	if err := os.Chmod(plain, 0o700|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	if !elevates(plain) {
		t.Fatal("a setgid file elevates")
	}
}

func TestRunExactLeavesNoNewPrivsAsUnderGoTest(t *testing.T) {
	dir := fixture(t)
	status := "grep NoNewPrivs /proc/self/status; sh -c 'grep NoNewPrivs /proc/self/status'"
	var plain, filtered, exact bytes.Buffer
	p := exec.Command("sh", "-c", status)
	p.Stdout = &plain
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	f := exec.Command("sh", "-c", status)
	f.Stdout = &filtered
	if _, err := traced(t, dir, f); err != nil {
		t.Fatal(err)
	}
	e := exec.Command("sh", "-c", status)
	e.Stdout = &exact
	if _, err := tracedExact(t, dir, e); err != nil {
		t.Fatal(err)
	}
	if got := noNewPrivs(t, exact.String()); got != noNewPrivs(t, plain.String()) || got != "0" {
		t.Fatalf("exact tracing: NoNewPrivs %q, a plain run has %q", got, noNewPrivs(t, plain.String()))
	}
	if exact.String() != plain.String() {
		t.Fatalf("exact tracing changed a child's status: %q against %q", exact.String(), plain.String())
	}
	if noNewPrivs(t, filtered.String()) != "1" {
		t.Fatal("the filtered mode is expected to set no_new_privs, which is why a setuid helper needs the exact mode")
	}
}

func TestRunExactListsTheSameReadsAsTheFilteredMode(t *testing.T) {
	dir := fixture(t)
	script := "cat a.txt; test -e missing; sh -c 'cat sub/b.txt'; ./script.sh >/dev/null; echo x > written.txt"
	want, err := traced(t, dir, exec.Command("sh", "-c", script))
	if err != nil || !want.Complete {
		t.Fatalf("err %v complete %v", err, want.Complete)
	}
	got, err := tracedExact(t, dir, exec.Command("sh", "-c", script))
	if err != nil || !got.Complete || got.Privileged {
		t.Fatalf("err %v complete %v privileged %v", err, got.Complete, got.Privileged)
	}
	if !slices.Equal(got.Reads, want.Reads) {
		t.Fatalf("reads differ: exact %v, filtered %v", got.Reads, want.Reads)
	}
}

func TestRunExactRunsASetuidHelperWithItsPrivilegeAndOnlyOnce(t *testing.T) {
	helper := setuidHelper(t)
	if testing.Short() || helper == "" {
		t.Skip("no setuid helper on this runner")
	}
	dir := fixture(t)
	marker := filepath.Join(dir, "after")
	cmd := exec.Command("sh", "-c", `"$0" -V >/dev/null 2>&1; touch "`+marker+`"`, helper)
	tr, err := tracedExact(t, dir, cmd)
	if err != nil {
		t.Fatalf("the command must finish as under go test: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the command did not run past the privileged exec")
	}
	if tr.Complete || !tr.Privileged {
		t.Fatalf("a trace that lost a setuid helper's subtree must not be complete and must say why: %+v", tr)
	}
}

func TestRunFilteredReportsAPrivilegedExec(t *testing.T) {
	helper := setuidHelper(t)
	if testing.Short() || helper == "" {
		t.Skip("no setuid helper on this runner")
	}
	dir := fixture(t)
	tr, _ := traced(t, dir, exec.Command("sh", "-c", `"$0" -V >/dev/null 2>&1`, helper))
	if tr.Complete || !tr.Privileged {
		t.Fatalf("got %+v", tr)
	}
}

func TestWaitStoppedLeavesAnExitedTraceeForItsParent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := exec.Command("/bin/true")
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := cmd.Start(); err != nil {
		if testing.Short() {
			t.Skip("ptrace unavailable here")
		}
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &ws, 0, nil); err != nil || !ws.Stopped() {
		t.Fatalf("exec stop: %v %v", ws, err)
	}
	if err := syscall.PtraceCont(pid, 0); err != nil {
		t.Fatal(err)
	}
	for {
		got, code, err := peekPID(pid)
		if err != nil {
			t.Fatal(err)
		}
		if got == pid && code == cldExited {
			break
		}
		time.Sleep(time.Millisecond)
	}
	got, _, err := waitStopped(pid)
	if err != nil || got != 0 {
		t.Fatalf("waitStopped on an exited tracee = %d, %v; want 0, nil", got, err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the parent could not wait for the exited tracee: %v", err)
	}
}

func TestWaitStoppedReportsTheStopAndItsEvent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := exec.Command("/bin/sh", "-c", "exec /bin/true")
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := cmd.Start(); err != nil {
		if testing.Short() {
			t.Skip("ptrace unavailable here")
		}
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	var first syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &first, 0, nil); err != nil || !first.Stopped() {
		t.Fatalf("exec stop: %v %v", first, err)
	}
	if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACEEXEC); err != nil {
		t.Fatal(err)
	}
	if err := syscall.PtraceCont(pid, 0); err != nil {
		t.Fatal(err)
	}
	var got int
	var ws unix.WaitStatus
	for range 5000 {
		var err error
		if got, ws, err = waitStopped(pid); err != nil {
			t.Fatal(err)
		}
		if got == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		if ws.TrapCause() == syscall.PTRACE_EVENT_EXEC {
			break
		}
		sig := 0
		if ws.TrapCause() < 0 {
			sig = int(ws.StopSignal())
		}
		if err := syscall.PtraceCont(pid, sig); err != nil {
			t.Fatal(err)
		}
	}
	if got != pid || !ws.Stopped() || ws.TrapCause() != syscall.PTRACE_EVENT_EXEC {
		t.Fatalf("waitStopped = %d, %v (trap cause %d); want %d, a stop with PTRACE_EVENT_EXEC", got, ws, ws.TrapCause(), pid)
	}
}

func TestWaitedForRejectsAnExitThatWasReapedBeforeWait(t *testing.T) {
	reaped := os.NewSyscallError("waitid", unix.ECHILD)
	for _, c := range []struct {
		name     string
		complete bool
		err      error
		want     bool
	}{
		{"complete and clean", true, nil, true},
		{"complete and failed", true, errors.New("exit status 1"), true},
		{"reaped before wait", true, reaped, false},
		{"incomplete", false, nil, false},
	} {
		if got := waitedFor(c.complete, c.err); got != c.want {
			t.Errorf("%s: waitedFor = %v, want %v", c.name, got, c.want)
		}
	}
}

func stormCmd(t *testing.T, dir string, env string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), env+"="+dir)
	cmd.Dir = dir
	return cmd
}

func countStops(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	onFinish = func(stops int) { n.Store(int64(stops)) }
	t.Cleanup(func() { onFinish = nil })
	return &n
}

func TestRunDescendantsDoesNotStopForTheSyscallsOfItsOwnProcess(t *testing.T) {
	dir := fixture(t)
	stops := countStops(t)
	tr, err := RunDescendants(stormCmd(t, dir, stormEnv), []string{dir}, nil, nil)
	if testing.Short() || errors.Is(err, ErrUnsupported) {
		t.Skip("ptrace unavailable here")
	}
	if err != nil || !tr.Complete || tr.Privileged || !has(tr, "open", dir+"/a.txt") {
		t.Fatalf("err %v trace %+v", err, tr)
	}
	if got := stops.Load(); got > stormStatCalls/4 {
		t.Fatalf("%d stops for a process that made %d syscalls of its own", got, stormStatCalls)
	}
	exact := countStops(t)
	if _, err := RunExact(stormCmd(t, dir, stormEnv), []string{dir}, nil); err != nil {
		t.Fatal(err)
	}
	if exact.Load() < stormStatCalls {
		t.Fatalf("exact tracing made %d stops, the storm was not measured", exact.Load())
	}
}

func TestRunDescendantsListsTheSameReadsOfTheChildrenAsTheExactMode(t *testing.T) {
	dir := fixture(t)
	script := "cat a.txt; /bin/sh -c 'cat sub/b.txt'; ./script.sh >/dev/null"
	want, err := tracedExact(t, dir, exec.Command("sh", "-c", script))
	if err != nil || !want.Complete {
		t.Fatalf("err %v complete %v", err, want.Complete)
	}
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = dir
	got, err := RunDescendants(cmd, []string{dir}, nil, nil)
	if err != nil || !got.Complete || got.Privileged {
		t.Fatalf("err %v trace %+v", err, got)
	}
	if !slices.Equal(got.Reads, want.Reads) {
		t.Fatalf("reads differ: descendants %v, exact %v", got.Reads, want.Reads)
	}
}

func TestRunDescendantsIsNotCompleteWhenItsOwnProcessExecsAnotherImage(t *testing.T) {
	dir := fixture(t)
	tr, err := RunDescendants(stormCmd(t, dir, reexecEnv), []string{dir}, nil, nil)
	if testing.Short() || errors.Is(err, ErrUnsupported) {
		t.Skip("ptrace unavailable here")
	}
	if err != nil || tr.Complete {
		t.Fatalf("err %v trace %+v: a process that replaces its own image after the launch exec hides what the new image read", err, tr)
	}
}
