//go:build linux

package app

import (
	"bytes"
	"encoding/binary"
	"os"
	"syscall"

	"github.com/versatile-sh/vxc/test/recovery"
)

func watchDir(dir string, found func(name string)) func() {
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return func() {}
	}
	if _, err := syscall.InotifyAddWatch(fd, dir, syscall.IN_CLOSE_WRITE|syscall.IN_MOVED_TO); err != nil {
		syscall.Close(fd)
		return func() {}
	}
	f := os.NewFile(uintptr(fd), "inotify")
	done := make(chan struct{})
	var guard recovery.Guard
	go func() {
		defer guard.Done(func() { close(done) })
		buf := make([]byte, 64<<10)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			for off := 0; off+syscall.SizeofInotifyEvent <= n; {
				size := int(binary.NativeEndian.Uint32(buf[off+12:]))
				name := buf[off+syscall.SizeofInotifyEvent : off+syscall.SizeofInotifyEvent+size]
				found(string(bytes.TrimRight(name, "\x00")))
				off += syscall.SizeofInotifyEvent + size
			}
		}
	}()
	return func() {
		f.Close()
		<-done
		guard.Rethrow()
	}
}
