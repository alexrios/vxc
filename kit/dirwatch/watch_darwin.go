//go:build darwin

package dirwatch

import (
	"errors"
	"syscall"
)

const (
	oEvtonly = 0x8000

	vnodeFlags = syscall.NOTE_WRITE |
		syscall.NOTE_RENAME |
		syscall.NOTE_DELETE |
		syscall.NOTE_ATTRIB |
		syscall.NOTE_EXTEND |
		syscall.NOTE_REVOKE

	keventBatchSize = 512
)

type backend struct {
	kq  int
	fds []int
}

func newWatcher(targets watchTargets, opts Options) (*Watcher, error) {
	maxFDs := opts.MaxFDs
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl); err == nil && rl.Cur > 0 && maxFDs > 0 {
		half := rl.Cur / 2
		if half < uint64(maxFDs) {
			maxFDs = int(half) //nolint:gosec // half < uint64(maxFDs) fits in int
		}
	}
	total := len(targets.dirs) + len(targets.files)
	if maxFDs < 16 || total > maxFDs {
		return nil, ErrWatchLimit
	}

	kq, err := syscall.Kqueue()
	if err != nil {
		if isFDLimitErr(err) {
			return nil, ErrWatchLimit
		}
		return nil, err
	}
	syscall.CloseOnExec(kq)

	fds := make([]int, 0, total)
	cleanup := func() {
		for _, fd := range fds {
			_ = syscall.Close(fd)
		}
		_ = syscall.Close(kq)
	}

	openAll := func(paths []string) (vanished bool, openErr error) {
		for _, p := range paths {
			fd, err := syscall.Open(p, oEvtonly|syscall.O_CLOEXEC, 0)
			if err != nil {
				if isFDLimitErr(err) {
					return false, ErrWatchLimit
				}
				if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
					return true, nil
				}
				return false, err
			}
			fds = append(fds, fd)
		}
		return false, nil
	}

	for _, group := range [][]string{targets.dirs, targets.files} {
		vanished, err := openAll(group)
		if err != nil {
			cleanup()
			return nil, err
		}
		if vanished {
			cleanup()
			return &Watcher{
				dirty:   true,
				dirSet:  targets.dirSet,
				backend: backend{kq: -1},
			}, nil
		}
	}

	batch := make([]syscall.Kevent_t, 0, min(len(fds), keventBatchSize))
	for _, fd := range fds {
		batch = append(batch, syscall.Kevent_t{
			Ident:  uint64(fd), //nolint:gosec // fd is a non-negative OS file descriptor
			Filter: syscall.EVFILT_VNODE,
			Flags:  syscall.EV_ADD | syscall.EV_ENABLE | syscall.EV_CLEAR,
			Fflags: vnodeFlags,
		})
		if len(batch) == keventBatchSize {
			if _, err := syscall.Kevent(kq, batch, nil, nil); err != nil {
				cleanup()
				return nil, err
			}
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		if _, err := syscall.Kevent(kq, batch, nil, nil); err != nil {
			cleanup()
			return nil, err
		}
	}

	return &Watcher{
		dirSet: targets.dirSet,
		backend: backend{
			kq:  kq,
			fds: fds,
		},
	}, nil
}

func (b *backend) pollDirtyLocked() bool {
	if b.kq < 0 {
		return true
	}
	var events [16]syscall.Kevent_t
	var zero syscall.Timespec
	for {
		n, err := syscall.Kevent(b.kq, nil, events[:], &zero)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return true
		}
		return n > 0
	}
}

func (b *backend) closeLocked() error {
	var firstErr error
	for _, fd := range b.fds {
		if err := syscall.Close(fd); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	b.fds = nil
	if b.kq >= 0 {
		if err := syscall.Close(b.kq); err != nil && firstErr == nil {
			firstErr = err
		}
		b.kq = -1
	}
	return firstErr
}

func (b *backend) fdCountLocked() int {
	n := len(b.fds)
	if b.kq >= 0 {
		n++
	}
	return n
}

func isFDLimitErr(err error) bool {
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE)
}
