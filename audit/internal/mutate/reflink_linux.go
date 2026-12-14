//go:build linux

package mutate

import (
	"os"
	"syscall"
)

const ficlone = 0x40049409

func reflink(dst, src *os.File) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, dst.Fd(), ficlone, src.Fd())
	if errno != 0 {
		return errno
	}
	return nil
}
