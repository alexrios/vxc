//go:build linux

package mutate

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const trackedEvents = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MODIFY | syscall.IN_ATTRIB | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_CLOSE_WRITE

type tracker struct {
	fd    int
	root  string
	dirs  map[int32]string
	watch map[string]int32
	buf   []byte
}

func newTracker(root string) (*tracker, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return nil, err
	}
	return &tracker{fd: fd, root: root, dirs: map[int32]string{}, watch: map[string]int32{}, buf: make([]byte, 64<<10)}, nil
}

func (t *tracker) close() {
	syscall.Close(t.fd)
}

func (t *tracker) watchTree(rel string) error {
	return filepath.WalkDir(filepath.Join(t.root, rel), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			return nil
		}
		r, _ := filepath.Rel(t.root, path)
		if _, ok := t.watch[r]; ok {
			return nil
		}
		wd, err := syscall.InotifyAddWatch(t.fd, path, trackedEvents)
		if err != nil {
			return err
		}
		t.dirs[int32(wd)] = r
		t.watch[r] = int32(wd)
		return nil
	})
}

func (t *tracker) forget(rel string) {
	if _, ok := t.watch[rel]; !ok {
		return
	}
	prefix := rel + string(filepath.Separator)
	for path, wd := range t.watch {
		if path == rel || strings.HasPrefix(path, prefix) {
			syscall.InotifyRmWatch(t.fd, uint32(wd))
			delete(t.dirs, wd)
			delete(t.watch, path)
		}
	}
}

func (t *tracker) drain() (dirty map[string]bool, overflow bool) {
	dirty = map[string]bool{}
	for {
		n, err := syscall.Read(t.fd, t.buf)
		if err != nil || n <= 0 {
			if err == syscall.EINTR {
				continue
			}
			return dirty, false
		}
		for off := 0; off+syscall.SizeofInotifyEvent <= n; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&t.buf[off]))
			size := syscall.SizeofInotifyEvent + int(ev.Len)
			if ev.Mask&syscall.IN_Q_OVERFLOW != 0 {
				return dirty, true
			}
			dir, known := t.dirs[ev.Wd]
			if ev.Mask&syscall.IN_IGNORED != 0 {
				delete(t.dirs, ev.Wd)
				delete(t.watch, dir)
			} else if known {
				name := ""
				if ev.Len > 0 {
					raw := t.buf[off+syscall.SizeofInotifyEvent : off+size]
					for i, c := range raw {
						if c == 0 {
							raw = raw[:i]
							break
						}
					}
					name = string(raw)
				}
				dirty[filepath.Join(dir, name)] = true
			}
			off += size
		}
	}
}
