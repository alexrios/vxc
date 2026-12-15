// Package dirwatch provides a zero-dependency, low-overhead filesystem watcher
// that detects whether any file or directory under a module root has changed.
package dirwatch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// DefaultMaxDirs is the maximum number of directories watched per root before
	// dirwatch declines to watch and returns ErrWatchLimit.
	DefaultMaxDirs = 2048

	// DefaultMaxFDs is the maximum number of file descriptors opened per root on
	// platforms that watch individual file descriptors (darwin).
	DefaultMaxFDs = 8192
)

type watchError string

func (e watchError) Error() string { return string(e) }

const (
	// ErrUnsupported is returned on platforms without a native watcher backend.
	ErrUnsupported watchError = "dirwatch: unsupported platform"

	// ErrWatchLimit is returned when a tree exceeds MaxDirs, MaxFDs, or OS FD/watch limits.
	ErrWatchLimit watchError = "dirwatch: watch limit exceeded"
)

// Options configures a Watcher. Zero fields use their defaults.
type Options struct {
	MaxDirs   int
	MaxFDs    int
	ExtraDirs []string
}

// Watcher tracks whether any file or directory in a watched tree has changed
// since New returned. It is safe for concurrent use.
type Watcher struct {
	mu     sync.Mutex
	dirty  bool
	closed bool
	dirSet map[string]struct{}
	backend
}

// New creates a Watcher covering non-vendor, non-.git directories under root,
// ancestor config/module directories, and opts.ExtraDirs.
func New(root string, opts Options) (*Watcher, error) {
	if opts.MaxDirs <= 0 {
		opts.MaxDirs = DefaultMaxDirs
	}
	if opts.MaxFDs <= 0 {
		opts.MaxFDs = DefaultMaxFDs
	}
	targets, err := collectTargets(root, opts)
	if err != nil {
		return nil, err
	}
	return newWatcher(targets, opts)
}

// Dirty reports whether any filesystem event has been observed since New, or
// whether the watcher is closed or encountered an internal error.
func (w *Watcher) Dirty() bool {
	if w == nil {
		return true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dirty || w.closed {
		return true
	}
	if w.pollDirtyLocked() {
		w.dirty = true
		return true
	}
	return false
}

// Close releases all OS file descriptors held by the watcher. Calling Close more
// than once is safe and returns nil after the first call.
func (w *Watcher) Close() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	return w.closeLocked()
}

// DirCount returns the number of directories covered by the watcher.
func (w *Watcher) DirCount() int {
	if w == nil {
		return 0
	}
	return len(w.dirSet)
}

// FDCount returns the number of OS file descriptors currently held by the watcher.
func (w *Watcher) FDCount() int {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fdCountLocked()
}

// CoversDir reports whether dir (canonicalized) is among the directories watched.
func (w *Watcher) CoversDir(dir string) bool {
	if w == nil || dir == "" {
		return false
	}
	_, ok := w.dirSet[canonicalPath(dir)]
	return ok
}

type watchTargets struct {
	dirs   []string
	dirSet map[string]struct{}
	files  []string
}

var ancestorWatchFiles = [...]string{
	"go.mod",
	"go.sum",
	"go.work",
	".golangci.yml",
	".golangci.yaml",
	"vxc.yml",
	"vxc.yaml",
}

func collectTargets(root string, opts Options) (watchTargets, error) {
	canonRoot := canonicalPath(root)
	info, err := os.Stat(canonRoot)
	if err != nil {
		return watchTargets{}, err
	}
	if !info.IsDir() {
		return watchTargets{}, &os.PathError{Op: "dirwatch", Path: canonRoot, Err: fs.ErrInvalid}
	}

	out := watchTargets{
		dirSet: make(map[string]struct{}),
	}
	fileSet := make(map[string]struct{})
	addDir := func(d string) error {
		if _, ok := out.dirSet[d]; ok {
			return nil
		}
		if len(out.dirSet) >= opts.MaxDirs {
			return ErrWatchLimit
		}
		out.dirSet[d] = struct{}{}
		out.dirs = append(out.dirs, d)
		return nil
	}
	addFile := func(f string) {
		if _, ok := fileSet[f]; ok {
			return
		}
		fileSet[f] = struct{}{}
		out.files = append(out.files, f)
	}

	err = filepath.WalkDir(canonRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			if path != canonRoot && skipDirName(d.Name()) {
				return filepath.SkipDir
			}
			return addDir(path)
		}
		if d.Type().IsRegular() {
			addFile(path)
		}
		return nil
	})
	if err != nil {
		return watchTargets{}, err
	}

	for cur := filepath.Dir(canonRoot); cur != "" && cur != canonRoot; {
		found := false
		for _, name := range ancestorWatchFiles {
			candidate := filepath.Join(cur, name)
			if st, statErr := os.Stat(candidate); statErr == nil && !st.IsDir() {
				found = true
				addFile(candidate)
			}
		}
		if found {
			if err := addDir(cur); err != nil {
				return watchTargets{}, err
			}
		}
		next := filepath.Dir(cur)
		if next == cur {
			break
		}
		cur = next
	}

	for _, extra := range opts.ExtraDirs {
		if extra == "" {
			continue
		}
		canon := canonicalPath(extra)
		if _, ok := out.dirSet[canon]; ok {
			continue
		}
		st, statErr := os.Stat(canon)
		if statErr != nil || !st.IsDir() {
			continue
		}
		if err := addDir(canon); err != nil {
			return watchTargets{}, err
		}
		entries, readErr := os.ReadDir(canon)
		if readErr != nil {
			continue
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				addFile(filepath.Join(canon, e.Name()))
			}
		}
	}

	return out, nil
}

func skipDirName(name string) bool {
	return strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules"
}

func canonicalPath(p string) string {
	if p == "" {
		return ""
	}
	c := filepath.Clean(p)
	if abs, err := filepath.Abs(c); err == nil {
		c = abs
	}
	if resolved, err := filepath.EvalSymlinks(c); err == nil {
		return resolved
	}
	return c
}
