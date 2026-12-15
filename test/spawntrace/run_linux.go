//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	noDir           = -1
	noFlags         = -1
	atFDCWD         = -100
	grace           = 5 * time.Second
	drainTick       = time.Millisecond
	minWait         = 20 * time.Microsecond
	handshake       = 10 * time.Second
	execTries       = 5000
	procTries       = 3
	cldExited       = 1
	cldKilled       = 2
	cldDumped       = 3
	maxPath         = 4096
	chunk           = 512
	ptraceExactOpts = unix.PTRACE_O_TRACESYSGOOD | unix.PTRACE_O_TRACEFORK | unix.PTRACE_O_TRACEVFORK | unix.PTRACE_O_TRACECLONE | unix.PTRACE_O_TRACEEXEC | unix.PTRACE_O_EXITKILL
	getSyscallInfo  = 0x420e
	syscallEntry    = 1
	ptraceOpts      = unix.PTRACE_O_TRACESECCOMP | unix.PTRACE_O_TRACEFORK | unix.PTRACE_O_TRACEVFORK | unix.PTRACE_O_TRACECLONE | unix.PTRACE_O_TRACEEXEC | unix.PTRACE_O_EXITKILL
)

type call struct {
	op    string
	path  int
	dirfd int
	flags int
	lossy bool
}

type regs [64]uint64

type remoteIov struct {
	base uintptr
	size uintptr
}

type result struct {
	panicked   *recovery.PanicError
	reads      []Read
	complete   bool
	privileged bool
}

var readlink = os.Readlink

var startTracer = func(f func()) { go f() }

var afterAttach func()

var onFinish func(stops int)

var (
	armed    atomic.Bool
	disabled atomic.Bool
)

// Serve runs first in main and in TestMain: it becomes the launcher of a traced command when Run started this process
// for that, and otherwise arms Run for this process.
func Serve(args []string) {
	if len(args) > 2 && (args[1] == launchArg || args[1] == launchExactArg) {
		os.Exit(launch(args[2:], args[1] == launchExactArg))
	}
	armed.Store(true)
}

// Run runs cmd and returns what it and every process it starts read under the directories roots, and cmd's wait error;
// ErrUnsupported means cmd did not run, and a Trace that is not Complete lost a read and must not key anything.
func Run(cmd *exec.Cmd, roots []string) (Trace, error) {
	return RunObserved(cmd, roots, nil)
}

// RunObserved is Run that calls exited with the command's pid once it has exited and before it is waited for.
func RunObserved(cmd *exec.Cmd, roots []string, exited func(pid int)) (Trace, error) {
	return runObserved(cmd, roots, nil, exited, false, false)
}

// RunExact is RunObserved with no seccomp filter and so no no_new_privs: a setuid helper keeps its privilege, as under go
// test, at the price of its process being detached (the trace is not Complete, Privileged is set).
func RunExact(cmd *exec.Cmd, roots []string, exited func(pid int)) (Trace, error) {
	return runObserved(cmd, roots, nil, exited, true, false)
}

// RunDescendants is RunExact that stops only for the processes the command starts, not for its own process: its own
// reads are the test log's to record, and its syscalls are the cost that makes exact tracing of a whole test binary slow.
func RunDescendants(cmd *exec.Cmd, roots []string, started, exited func(pid int)) (Trace, error) {
	return runObserved(cmd, roots, started, exited, true, true)
}

// RunStarted is RunObserved, or RunExact when exact is set, that also calls started with the command's pid once it has started.
func RunStarted(cmd *exec.Cmd, roots []string, exact bool, started, exited func(pid int)) (Trace, error) {
	return runObserved(cmd, roots, started, exited, exact, false)
}

func runObserved(cmd *exec.Cmd, roots []string, started, exited func(pid int), exact, rootFree bool) (Trace, error) {
	self, err := os.Executable()
	if err != nil || !armed.Load() || disabled.Load() {
		return Trace{}, ErrUnsupported
	}
	goR, goW, err := os.Pipe()
	if err != nil {
		return Trace{}, ErrUnsupported
	}
	ackR, ackW, err := os.Pipe()
	if err != nil {
		goR.Close()
		goW.Close()
		return Trace{}, ErrUnsupported
	}
	argv := cmd.Args
	if len(argv) == 0 {
		argv = []string{cmd.Path}
	}
	arg := launchArg
	if exact {
		arg = launchExactArg
	}
	cancelled := make(chan struct{})
	if cmd.Cancel != nil {
		var once sync.Once
		if cmd.WaitDelay == 0 {
			cmd.WaitDelay = grace
		}
		cmd.Cancel = func() error {
			once.Do(func() { close(cancelled) })
			return proc.Kill(cmd)
		}
	}
	cmd.Args = slices.Concat([]string{self, arg, cmd.Path}, argv)
	cmd.Path = self
	cmd.ExtraFiles = []*os.File{goR, ackW}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	release, err := proc.Start(cmd)
	goR.Close()
	ackW.Close()
	if err != nil {
		goW.Close()
		ackR.Close()
		return Trace{}, ErrUnsupported
	}
	defer release()
	defer ackR.Close()
	pid := cmd.Process.Pid
	if started != nil {
		started(pid)
	}
	abort := func() (Trace, error) {
		goW.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		disabled.Store(true)
		return Trace{}, ErrUnsupported
	}
	var tidb [4]byte
	if !readFull(ackR, tidb[:]) {
		return abort()
	}
	done := make(chan result, 1)
	reaped := make(chan struct{})
	defer close(reaped)
	attached := make(chan error, 1)
	rootGone := make(chan struct{})
	tracerTid := int(binary.LittleEndian.Uint32(tidb[:]))
	startTracer(func() {
		trace(pid, tracerTid, roots, exact, rootFree, cancelled, attached, rootGone, reaped, done, func() { _ = proc.Kill(cmd) })
	})
	if err := <-attached; err != nil {
		if res := <-done; res.panicked != nil {
			_, _ = abort()
			return Trace{}, &PanicError{*res.panicked}
		}
		return abort()
	}
	_, werr := goW.Write([]byte{1})
	goW.Close()
	var ack [1]byte
	if werr != nil || !readFull(ackR, ack[:]) {
		_ = cmd.Process.Kill()
		if res := <-done; res.panicked != nil {
			_, _ = abort()
			return Trace{}, &PanicError{*res.panicked}
		}
		return abort()
	}
	if !await(rootGone, cancelled) {
		_ = cmd.Process.Kill()
		return Trace{}, cmd.Wait()
	}
	if exited != nil {
		exited(pid)
	}
	runErr := cmd.Wait()
	select {
	case res := <-done:
		if res.panicked != nil {
			return Trace{}, &PanicError{*res.panicked}
		}
		return Trace{Reads: res.reads, Complete: waitedFor(res.complete, runErr), Privileged: res.privileged}, runErr
	case <-time.After(grace):
		return Trace{}, runErr
	}
}

func waitedFor(complete bool, err error) bool {
	return complete && !errors.Is(err, unix.ECHILD)
}

func await(ch <-chan struct{}, cancelled <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	case <-cancelled:
	}
	select {
	case <-ch:
		return true
	case <-time.After(2 * grace):
		return false
	}
}

func readFull(f *os.File, b []byte) bool {
	stop := time.AfterFunc(handshake, func() { _ = f.SetReadDeadline(time.Unix(1, 0)) })
	defer stop.Stop()
	n := 0
	for n < len(b) {
		m, err := f.Read(b[n:])
		n += m
		if err != nil {
			return false
		}
	}
	return true
}

func launch(args []string, exact bool) int {
	runtime.LockOSThread()
	var tid [4]byte
	binary.LittleEndian.PutUint32(tid[:], uint32(syscall.Gettid()))
	if _, err := syscall.Write(4, tid[:]); err != nil {
		return 125
	}
	var b [1]byte
	for {
		n, err := syscall.Read(3, b[:])
		if err == syscall.EINTR {
			continue
		}
		if n != 1 || err != nil {
			return 125
		}
		break
	}
	syscall.Close(3)
	if !exact && installFilter() != nil {
		return 125
	}
	syscall.CloseOnExec(4)
	if _, err := syscall.Write(4, b[:]); err != nil {
		return 125
	}
	var err error
	for range execTries {
		if err = syscall.Exec(args[0], args[1:], syscall.Environ()); err != syscall.ETXTBSY {
			break
		}
		time.Sleep(time.Millisecond)
	}
	fmt.Fprintf(os.Stderr, "spawntrace: exec %s: %v\n", args[0], err)
	return 127
}

func installFilter() error {
	prog := buildFilter()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	fp := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}
	_, _, e := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, 0, uintptr(unsafe.Pointer(&fp)))
	runtime.KeepAlive(prog)
	if e != 0 {
		return e
	}
	return nil
}

func buildFilter() []unix.SockFilter {
	nrs := slices.Sorted(maps.Keys(calls))
	load := func(off uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: off}
	}
	ret := func(v uint32) unix.SockFilter { return unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: v} }
	f := []unix.SockFilter{
		load(4),
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 1, K: auditArch},
		ret(unix.SECCOMP_RET_TRACE),
		load(0),
	}
	for i, nr := range nrs {
		f = append(f, unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: uint8(len(nrs) - i), K: uint32(nr)})
	}
	return append(f, ret(unix.SECCOMP_RET_ALLOW), ret(unix.SECCOMP_RET_TRACE))
}

type tracer struct {
	roots      []string
	reads      map[Read]struct{}
	complete   bool
	scratch    [chunk]byte
	page       uintptr
	live       map[int]struct{}
	root       int
	tid        int
	self       int
	exact      bool
	rootFree   bool
	stops      int
	rootExecs  int
	group      map[int]bool
	privileged bool
}

func trace(pid, tid int, roots []string, exact, rootFree bool, cancelled <-chan struct{}, attached chan<- error, rootGone chan<- struct{}, reaped <-chan struct{}, done chan<- result, kill func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	attachedSent, rootClosed, doneSent := false, false, false
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		kill()
		p := recovery.PanicError{Value: r, Stack: string(debug.Stack())}
		if rp, ok := r.(recovery.PanicError); ok {
			p = rp
		}
		if !attachedSent {
			attached <- errors.New("tracer panicked")
		}
		if !rootClosed {
			close(rootGone)
		}
		if !doneSent {
			done <- result{panicked: &p}
		}
		<-reaped
	}()
	opts := uintptr(ptraceOpts)
	if exact {
		opts = ptraceExactOpts
	}
	if _, _, e := unix.Syscall6(unix.SYS_PTRACE, unix.PTRACE_SEIZE, uintptr(tid), 0, opts, 0, 0); e != 0 {
		attachedSent, rootClosed, doneSent = true, true, true
		attached <- e
		close(rootGone)
		done <- result{}
		return
	}
	attachedSent = true
	attached <- nil
	if afterAttach != nil {
		afterAttach()
	}
	t := &tracer{roots: roots, reads: map[Read]struct{}{}, complete: true, page: uintptr(os.Getpagesize()), live: map[int]struct{}{}, root: pid, tid: tid, self: unix.Gettid(), exact: exact, rootFree: rootFree, group: map[int]bool{pid: true}}
	t.serve(pid, tid, cancelled)
	delete(t.live, pid)
	delete(t.live, tid)
	rootClosed = true
	close(rootGone)
	t.drain()
	t.reap()
	doneSent = true
	if onFinish != nil {
		onFinish(t.stops)
	}
	done <- t.result()
	<-reaped
}

func (t *tracer) serve(pid, tid int, cancelled <-chan struct{}) {
	wait := minWait
	var giveUp <-chan time.Time
	for {
		select {
		case <-cancelled:
			cancelled = nil
			t.fail(pid)
			t.killLive()
			giveUp = time.After(grace)
		case <-giveUp:
			return
		default:
		}
		p, code, err := peek()
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.ECHILD):
			return
		case err != nil:
			t.fail(pid)
			return
		}
		exited := code == cldExited || code == cldKilled || code == cldDumped
		if exited && (p == pid || p == tid) {
			return
		}
		if !t.owns(p) {
			if t.poll(pid, tid) {
				return
			}
			continue
		}
		switch got, ws, err := t.wait(p); {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			t.fail(pid)
			return
		case got == 0:
			wait = idle(wait)
		default:
			wait = minWait
			t.handle(p, ws)
		}
	}
}

func idle(wait time.Duration) time.Duration {
	time.Sleep(wait)
	return min(wait*2, drainTick)
}

func (t *tracer) killLive() {
	for p := range t.live {
		_ = unix.Kill(p, unix.SIGKILL)
	}
}

func tracerOf(p int) (int, bool) {
	for range procTries {
		b, err := os.ReadFile("/proc/" + strconv.Itoa(p) + "/status")
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ESRCH) {
			return 0, false
		}
		if err != nil {
			time.Sleep(drainTick)
			continue
		}
		_, rest, ok := strings.Cut(string(b), "\nTracerPid:")
		if !ok {
			return 0, false
		}
		line, _, _ := strings.Cut(rest, "\n")
		n, err := strconv.Atoi(strings.TrimSpace(line))
		return n, err == nil
	}
	return 0, false
}

func (t *tracer) owns(p int) bool {
	if _, ok := t.live[p]; ok {
		return true
	}
	n, ok := tracerOf(p)
	return ok && n == t.self
}

func (t *tracer) prune() {
	for p := range t.live {
		if n, ok := tracerOf(p); !ok || n != t.self {
			delete(t.live, p)
		}
	}
}

func (t *tracer) poll(pid, tid int) bool {
	watched := slices.Collect(maps.Keys(t.live))
	for _, p := range append(watched, pid, tid) {
		got, code, err := peekPID(p)
		if err != nil || got == 0 {
			continue
		}
		if code == cldExited || code == cldKilled || code == cldDumped {
			if p == pid || p == tid {
				return true
			}
		}
		if _, ws, err := t.wait(p); err == nil {
			t.handle(p, ws)
		}
	}
	time.Sleep(drainTick)
	return false
}

func (t *tracer) fail(pid int) {
	t.complete = false
	_ = unix.Kill(pid, unix.SIGKILL)
}

func (t *tracer) drain() {
	t.prune()
	for range grace / drainTick {
		if len(t.live) == 0 {
			return
		}
		for p := range t.live {
			switch wpid, ws, err := t.wait(p); {
			case errors.Is(err, unix.ECHILD):
				delete(t.live, p)
			case err == nil && wpid == p:
				t.handle(p, ws)
			}
		}
		time.Sleep(drainTick)
	}
	t.complete = t.complete && len(t.live) == 0
}

func (t *tracer) reap() {
	t.prune()
	budget := grace / drainTick
	for p := range t.live {
		_ = unix.Kill(p, unix.SIGKILL)
		for ; budget > 0; budget-- {
			if got, _, err := t.wait(p); got == p || (err != nil && !errors.Is(err, unix.EINTR)) {
				break
			}
			time.Sleep(drainTick)
		}
		delete(t.live, p)
	}
}

func (t *tracer) wait(p int) (int, unix.WaitStatus, error) {
	if p == t.root || p == t.tid {
		return waitStopped(p)
	}
	var ws unix.WaitStatus
	got, err := unix.Wait4(p, &ws, unix.WALL|unix.WNOHANG, nil)
	return got, ws, err
}

func waitStopped(p int) (int, unix.WaitStatus, error) {
	var si [128]byte
	_, _, e := unix.Syscall6(unix.SYS_WAITID, unix.P_PID, uintptr(p), uintptr(unsafe.Pointer(&si[0])), unix.WSTOPPED|unix.WNOHANG|unix.WALL, 0, 0)
	if e == unix.ECHILD {
		return 0, 0, nil
	}
	if e != 0 {
		return 0, 0, e
	}
	got := int(int32(binary.LittleEndian.Uint32(si[16:])))
	if got == 0 {
		return 0, 0, nil
	}
	return got, unix.WaitStatus(binary.LittleEndian.Uint32(si[24:])<<8 | 0x7f), nil
}

func peek() (pid int, code int32, err error) {
	var si [128]byte
	_, _, e := unix.Syscall6(unix.SYS_WAITID, unix.P_ALL, 0, uintptr(unsafe.Pointer(&si[0])), unix.WEXITED|unix.WSTOPPED|unix.WNOWAIT|unix.WALL|unix.WNOTHREAD, 0, 0)
	if e != 0 {
		return 0, 0, e
	}
	return int(int32(binary.LittleEndian.Uint32(si[16:]))), int32(binary.LittleEndian.Uint32(si[8:])), nil
}

func peekPID(p int) (pid int, code int32, err error) {
	var si [128]byte
	_, _, e := unix.Syscall6(unix.SYS_WAITID, unix.P_PID, uintptr(p), uintptr(unsafe.Pointer(&si[0])), unix.WEXITED|unix.WSTOPPED|unix.WNOWAIT|unix.WNOHANG|unix.WALL, 0, 0)
	if e != 0 {
		return 0, 0, e
	}
	return int(int32(binary.LittleEndian.Uint32(si[16:]))), int32(binary.LittleEndian.Uint32(si[8:])), nil
}

func (t *tracer) handle(pid int, ws unix.WaitStatus) {
	switch {
	case ws.Exited() || ws.Signaled():
		delete(t.live, pid)
		if pid != t.root {
			delete(t.group, pid)
		}
	case ws.Stopped():
		t.live[pid] = struct{}{}
		t.stopped(pid, ws)
	}
}

func (t *tracer) result() result {
	reads := slices.SortedFunc(maps.Keys(t.reads), func(a, b Read) int {
		return cmp.Or(strings.Compare(a.Op, b.Op), strings.Compare(a.Path, b.Path))
	})
	return result{reads: reads, complete: t.complete, privileged: t.privileged}
}

func (t *tracer) inRoot(pid int) bool {
	if v, ok := t.group[pid]; ok {
		return v
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return false
	}
	_, rest, _ := strings.Cut(string(b), "\nTgid:")
	line, _, _ := strings.Cut(rest, "\n")
	n, err := strconv.Atoi(strings.TrimSpace(line))
	in := err == nil && n == t.root
	t.group[pid] = in
	return in
}

func (t *tracer) resume(pid, sig int) {
	if t.exact && (!t.rootFree || !t.inRoot(pid)) {
		_ = unix.PtraceSyscall(pid, sig)
		return
	}
	_ = unix.PtraceCont(pid, sig)
}

func (t *tracer) stopped(pid int, ws unix.WaitStatus) {
	t.stops++
	sig := int(ws.StopSignal())
	if t.exact && sig == int(unix.SIGTRAP)|0x80 {
		t.syscallStop(pid)
		return
	}
	switch int(uint32(ws) >> 16) {
	case unix.PTRACE_EVENT_SECCOMP:
		if t.syscall(pid) {
			t.privileged = true
			t.abandon(pid)
			return
		}
		t.resume(pid, 0)
	case unix.PTRACE_EVENT_FORK, unix.PTRACE_EVENT_VFORK, unix.PTRACE_EVENT_CLONE:
		if child, err := unix.PtraceGetEventMsg(pid); err == nil {
			t.live[int(child)] = struct{}{}
		}
		t.resume(pid, 0)
	case unix.PTRACE_EVENT_EXEC:
		if t.rootFree && t.inRoot(pid) {
			t.rootExecs++
			t.complete = t.complete && t.rootExecs == 1
		}
		t.resume(pid, 0)
	case unix.PTRACE_EVENT_STOP:
		if sig == int(unix.SIGTRAP) {
			t.resume(pid, 0)
			return
		}
		_, _, _ = unix.Syscall6(unix.SYS_PTRACE, unix.PTRACE_LISTEN, uintptr(pid), 0, 0, 0, 0)
	case 0:
		t.resume(pid, sig)
	default:
		t.resume(pid, 0)
	}
}

func (t *tracer) syscallStop(pid int) {
	var si [88]byte
	if _, _, e := unix.Syscall6(unix.SYS_PTRACE, getSyscallInfo, uintptr(pid), uintptr(len(si)), uintptr(unsafe.Pointer(&si[0])), 0, 0); e != 0 {
		t.complete = t.complete && e == unix.ESRCH
		t.resume(pid, 0)
		return
	}
	if si[0] == syscallEntry {
		if binary.LittleEndian.Uint32(si[4:]) != auditArch {
			t.complete = false
		} else if t.syscall(pid) {
			t.privileged, t.complete = true, false
			delete(t.live, pid)
			_ = unix.PtraceDetach(pid)
			return
		}
	}
	t.resume(pid, 0)
}

func (t *tracer) abandon(pid int) {
	t.complete = false
	_ = unix.Kill(pid, unix.SIGKILL)
	_ = unix.Kill(t.root, unix.SIGKILL)
}

func (t *tracer) syscall(pid int) bool {
	var r regs
	iov := unix.Iovec{Base: (*byte)(unsafe.Pointer(&r)), Len: uint64(unsafe.Sizeof(r))}
	if _, _, e := unix.Syscall6(unix.SYS_PTRACE, unix.PTRACE_GETREGSET, uintptr(pid), unix.NT_PRSTATUS, uintptr(unsafe.Pointer(&iov)), 0, 0); e != 0 {
		t.complete = t.complete && e == unix.ESRCH
		return false
	}
	nr, a := decode(&r)
	c, ok := calls[nr]
	if !ok {
		_, known := benign()[nr]
		t.complete = t.complete && t.exact && known
		return false
	}
	if c.lossy {
		t.complete = false
		return false
	}
	if (nr == unix.SYS_EXECVE || nr == unix.SYS_EXECVEAT) && t.privilegedExec(pid, nr, a, c) {
		return true
	}
	ops := [2]string{c.op}
	if c.flags != noFlags && a[c.flags]&unix.O_ACCMODE != unix.O_RDONLY {
		ops = [2]string{OpWrite, c.op}
		if a[c.flags]&unix.O_ACCMODE == unix.O_WRONLY {
			ops[1] = ""
		}
	}
	p, ok := t.readString(pid, uintptr(a[c.path]))
	if !ok {
		return false
	}
	dirfd := atFDCWD
	if c.dirfd != noDir {
		dirfd = int(int32(a[c.dirfd]))
	}
	if p == "" {
		return t.readThroughDescriptor(pid, dirfd, c)
	}
	abs, err := resolve(pid, dirfd, p)
	if err != nil {
		t.complete = t.complete && dirfd != atFDCWD && errors.Is(err, fs.ErrNotExist)
		return false
	}
	for _, root := range t.roots {
		if abs == root || strings.HasPrefix(abs, root+"/") {
			for _, op := range ops {
				if op != "" {
					t.reads[Read{Op: op, Path: abs}] = struct{}{}
				}
			}
			return false
		}
	}
	return false
}

func (t *tracer) readThroughDescriptor(pid, dirfd int, c call) bool {
	link := "/proc/" + strconv.Itoa(pid) + "/cwd"
	if dirfd != atFDCWD {
		link = "/proc/" + strconv.Itoa(pid) + "/fd/" + strconv.Itoa(dirfd)
	}
	abs, err := readlink(link)
	if err != nil {
		t.complete = t.complete && errors.Is(err, fs.ErrNotExist)
		return false
	}
	if !strings.HasPrefix(abs, "/") {
		return false
	}
	for _, root := range t.roots {
		if abs == root || strings.HasPrefix(abs, root+"/") {
			t.reads[Read{Op: c.op, Path: abs}] = struct{}{}
			return false
		}
	}
	return false
}

func (t *tracer) privilegedExec(pid int, nr uint64, a [5]uint64, c call) bool {
	p, ok := t.readString(pid, uintptr(a[c.path]))
	if !ok {
		return true
	}
	dirfd := atFDCWD
	if c.dirfd != noDir {
		dirfd = int(int32(a[c.dirfd]))
	}
	if !sharesRoot(pid) {
		return true
	}
	switch {
	case p == "" && nr == unix.SYS_EXECVEAT && a[4]&unix.AT_EMPTY_PATH != 0:
		link, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/fd/" + strconv.Itoa(dirfd))
		return err != nil || !strings.HasPrefix(link, "/") || elevates(link)
	case p == "":
		return false
	}
	abs, err := resolve(pid, dirfd, p)
	return err != nil || elevates(abs)
}

func sharesRoot(pid int) bool {
	dir := "/proc/" + strconv.Itoa(pid)
	root, err := os.Readlink(dir + "/root")
	if err != nil || root != "/" {
		return false
	}
	theirs, err := os.Readlink(dir + "/ns/mnt")
	if err != nil {
		return false
	}
	ours, err := os.Readlink("/proc/self/ns/mnt")
	return err == nil && ours == theirs
}

func elevates(path string) bool {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ENOTDIR):
		return false
	case err != nil:
		return true
	case info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0:
		return true
	}
	n, err := unix.Getxattr(path, "security.capability", nil)
	return n > 0 || err != nil && !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.ENOENT)
}

func resolve(pid, dirfd int, p string) (string, error) {
	if p[0] != '/' {
		link := "/proc/" + strconv.Itoa(pid) + "/cwd"
		if dirfd != atFDCWD {
			link = "/proc/" + strconv.Itoa(pid) + "/fd/" + strconv.Itoa(dirfd)
		}
		base, err := readlink(link)
		if err != nil {
			return "", err
		}
		p = base + "/" + p
	}
	return filepath.Clean(p), nil
}

func (t *tracer) readString(pid int, addr uintptr) (string, bool) {
	var out []byte
	for len(out) < maxPath {
		n := min(uintptr(chunk), t.page-addr%t.page)
		local := unix.Iovec{Base: &t.scratch[0], Len: uint64(n)}
		remote := remoteIov{base: addr, size: n}
		got, _, e := unix.Syscall6(unix.SYS_PROCESS_VM_READV, uintptr(pid), uintptr(unsafe.Pointer(&local)), 1, uintptr(unsafe.Pointer(&remote)), 1, 0)
		if e != 0 {
			t.complete = t.complete && e == unix.EFAULT
			return "", false
		}
		b := t.scratch[:got]
		if i := slices.Index(b, 0); i >= 0 {
			return string(append(out, b[:i]...)), true
		}
		out = append(out, b...)
		addr += got
	}
	t.complete = false
	return "", false
}
