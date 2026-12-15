//go:build linux

package dirwatch

import (
	"errors"
	"syscall"
)

const inotifyMask = syscall.IN_MODIFY |
	syscall.IN_ATTRIB |
	syscall.IN_CLOSE_WRITE |
	syscall.IN_MOVED_FROM |
	syscall.IN_MOVED_TO |
	syscall.IN_CREATE |
	syscall.IN_DELETE |
	syscall.IN_DELETE_SELF |
	syscall.IN_MOVE_SELF

type backend struct {
	fd int
}

func newWatcher(targets watchTargets, _ Options) (*Watcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		if isWatchLimitErr(err) {
			return nil, ErrWatchLimit
		}
		return nil, err
	}

	for _, dir := range targets.dirs {
		if _, err := syscall.InotifyAddWatch(fd, dir, inotifyMask); err != nil {
			_ = syscall.Close(fd)
			if isWatchLimitErr(err) {
				return nil, ErrWatchLimit
			}
			if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
				return &Watcher{
					dirty:   true,
					dirSet:  targets.dirSet,
					backend: backend{fd: -1},
				}, nil
			}
			return nil, err
		}
	}

	return &Watcher{
		dirSet:  targets.dirSet,
		backend: backend{fd: fd},
	}, nil
}

func (b *backend) pollDirtyLocked() bool {
	if b.fd < 0 {
		return true
	}
	var buf [4096]byte
	for {
		n, err := syscall.Read(b.fd, buf[:])
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if n > 0 {
			return true
		}
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			return false
		}
		return err != nil
	}
}

func (b *backend) closeLocked() error {
	if b.fd < 0 {
		return nil
	}
	err := syscall.Close(b.fd)
	b.fd = -1
	return err
}

func (b *backend) fdCountLocked() int {
	if b.fd >= 0 {
		return 1
	}
	return 0
}

func isWatchLimitErr(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE)
}
