//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	notifSize     = 80
	notifRespSize = 24
	notifDataSize = 64
	maxSupervisor = 8
)

type notifReq struct {
	id    uint64
	pid   uint32
	flags uint32
	nr    int32
	arch  uint32
	ip    uint64
	args  [6]uint64
}

type notifResp struct {
	id    uint64
	val   int64
	errno int32
	flags uint32
}

type notifSizes struct{ notif, resp, data uint16 }

const (
	modeAuto int32 = iota
	modePtrace
	modeNotify
)

var forcedMode atomic.Int32

var notifyProbe = sync.OnceValue(func() bool {
	self, err := os.Executable()
	if err != nil || !armed.Load() {
		return false
	}
	return exec.Command(self, launchProbeArg).Run() == nil
})

var (
	notifyAvailable = notifyProbe
	workerCount     = func() int { return max(1, min(runtime.GOMAXPROCS(0), maxSupervisor)) }
	lastNotify      atomic.Bool
)

func notifyWanted() bool {
	switch forcedMode.Load() {
	case modePtrace:
		return false
	case modeNotify:
		return true
	}
	return notifyAvailable()
}

func probeNotify() int {
	runtime.LockOSThread()
	var sz notifSizes
	if _, _, e := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_GET_NOTIF_SIZES, 0, uintptr(unsafe.Pointer(&sz))); e != 0 {
		return 1
	}
	if sz.notif != notifSize || sz.resp != notifRespSize || sz.data != notifDataSize {
		return 1
	}
	fd, err := installFilter(true)
	if err != nil {
		return 1
	}
	_ = unix.Close(fd)
	return 0
}

func launchNotify(args []string) int {
	runtime.LockOSThread()
	fd, err := installFilter(true)
	if err != nil {
		return 125
	}
	if err := syscall.Sendmsg(5, []byte{1}, syscall.UnixRights(fd), nil, 0); err != nil {
		return 125
	}
	syscall.Close(5)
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
	syscall.Close(fd)
	syscall.CloseOnExec(4)
	if _, err := syscall.Write(4, b[:]); err != nil {
		return 125
	}
	return execArgs(args)
}

func receiveListener(sock int) (int, bool) {
	tv := unix.NsecToTimeval(int64(handshake))
	if unix.SetsockoptTimeval(sock, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv) != nil {
		return 0, false
	}
	buf, oob := make([]byte, 1), make([]byte, unix.CmsgSpace(4))
	for {
		_, n, _, _, err := unix.Recvmsg(sock, buf, oob, unix.MSG_CMSG_CLOEXEC)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, false
		}
		msgs, err := unix.ParseSocketControlMessage(oob[:n])
		if err != nil || len(msgs) != 1 {
			return 0, false
		}
		fds, err := unix.ParseUnixRights(&msgs[0])
		if err != nil || len(fds) != 1 {
			return 0, false
		}
		return fds[0], true
	}
}

type supervisor struct {
	fd       int
	pid      int
	roots    []string
	skip     []string
	kill     func()
	mu       sync.Mutex
	reads    map[Read]struct{}
	complete bool
	priv     bool
	panicked *recovery.PanicError
	workers  sync.WaitGroup
}

func startSupervisors(fd, pid int, roots, env []string, kill func()) *supervisor {
	s := &supervisor{fd: fd, pid: pid, roots: roots, skip: skipPrefixes(roots, env), kill: kill, reads: map[Read]struct{}{}, complete: true}
	for range workerCount() {
		s.workers.Add(1)
		go s.work()
	}
	return s
}

func (s *supervisor) work() {
	t := &tracer{roots: s.roots, reads: map[Read]struct{}{}, complete: true, page: uintptr(os.Getpagesize()), root: s.pid, skip: s.skip}
	defer s.workers.Done()
	defer func() {
		if r := recover(); r != nil {
			p, ok := r.(recovery.PanicError)
			if !ok {
				p = recovery.PanicError{Value: r}
			}
			s.mu.Lock()
			s.panicked = &p
			s.mu.Unlock()
			s.kill()
		}
		s.mu.Lock()
		maps.Copy(s.reads, t.reads)
		s.complete = s.complete && t.complete
		s.priv = s.priv || t.privileged
		s.mu.Unlock()
	}()
	for {
		var nt notifReq
		if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(s.fd), unix.SECCOMP_IOCTL_NOTIF_RECV, uintptr(unsafe.Pointer(&nt))); e != 0 {
			if e == unix.EINTR || e == unix.ENOENT && !s.hungUp() {
				continue
			}
			return
		}
		resp := notifResp{id: nt.id, flags: unix.SECCOMP_USER_NOTIF_FLAG_CONTINUE}
		if nt.arch != auditArch {
			t.complete = false
		} else {
			var a [5]uint64
			copy(a[:], nt.args[:5])
			if t.observe(int(nt.pid), uint64(nt.nr), a) {
				t.privileged, t.complete = true, false
				resp = notifResp{id: nt.id, errno: -int32(unix.EPERM)}
				s.kill()
			}
		}
		_, _, _ = unix.Syscall(unix.SYS_IOCTL, uintptr(s.fd), unix.SECCOMP_IOCTL_NOTIF_SEND, uintptr(unsafe.Pointer(&resp)))
	}
}

func (s *supervisor) hungUp() bool {
	fds := []unix.PollFd{{Fd: int32(s.fd), Events: unix.POLLIN}}
	for {
		n, err := unix.Poll(fds, 1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err != nil || n > 0 && fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0
	}
}

func (s *supervisor) watch(pid int, rootGone chan<- struct{}, reaped <-chan struct{}, done chan<- result) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rootClosed, doneSent := false, false
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		s.kill()
		p := recovery.PanicError{Value: r, Stack: string(debug.Stack())}
		if rp, ok := r.(recovery.PanicError); ok {
			p = rp
		}
		if !rootClosed {
			close(rootGone)
		}
		if !doneSent {
			done <- result{panicked: &p}
		}
		<-reaped
	}()
	if afterAttach != nil {
		afterAttach()
	}
	var si unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &si, unix.WEXITED|unix.WNOWAIT, nil)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	rootClosed = true
	close(rootGone)
	finished := make(chan struct{})
	go func() {
		s.workers.Wait()
		close(finished)
	}()
	drained := true
	select {
	case <-finished:
	case <-time.After(grace):
		drained = false
		s.kill()
		select {
		case <-finished:
		case <-time.After(grace):
		}
	}
	unix.Close(s.fd)
	s.mu.Lock()
	var res result
	if s.panicked != nil {
		res = result{panicked: s.panicked}
	} else {
		agg := &tracer{reads: s.reads, complete: s.complete && drained, privileged: s.priv}
		res = agg.result()
	}
	s.mu.Unlock()
	doneSent = true
	done <- res
	<-reaped
}

func envValue(env []string, key string) string {
	for _, kv := range slices.Backward(env) {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func goRoot(env []string) string {
	if r := envValue(env, "GOROOT"); r != "" {
		return r
	}
	bin, err := exec.LookPath("go")
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}
	return filepath.Dir(filepath.Dir(bin))
}

func skipPrefixes(roots, env []string) []string {
	var out []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || p == "/" || !filepath.IsAbs(p) {
			return
		}
		for _, r := range roots {
			if r == p || strings.HasPrefix(r, p+"/") || strings.HasPrefix(p, r+"/") {
				return
			}
		}
		out = append(out, p)
	}
	add(goRoot(env))
	if c := envValue(env, "GOCACHE"); c != "" {
		add(c)
	} else if d, err := os.UserCacheDir(); err == nil {
		add(filepath.Join(d, "go-build"))
	}
	return out
}

// Mode reports the tracer the latest run used: "notify" or "ptrace".
func Mode() string {
	if lastNotify.Load() {
		return "notify"
	}
	return "ptrace"
}

// Prefer makes later runs use the named tracer, "ptrace" or "notify"; any other name restores the runtime choice.
func Prefer(mode string) {
	switch mode {
	case "ptrace":
		forcedMode.Store(modePtrace)
	case "notify":
		forcedMode.Store(modeNotify)
	default:
		forcedMode.Store(modeAuto)
	}
}
