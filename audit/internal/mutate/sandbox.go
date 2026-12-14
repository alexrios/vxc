package mutate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var forceCopy bool

type sandboxKey struct{}

const (
	sandboxExit    = 199
	modeOverlay    = "overlay"
	modeCopy       = "copy"
	copyLimitBytes = 2 << 30
)

var copySkip = map[string]bool{".git": true, "node_modules": true}

type sandboxState struct {
	mode    string
	base    string
	mu      sync.Mutex
	tmpl    map[string]*template
	free    map[string][]*lane
	counter atomic.Int64
	reflink atomic.Int32
}

type template struct {
	once sync.Once
	dir  string
	err  error
}

func sandboxOf(ctx context.Context) *sandboxState {
	sb, _ := ctx.Value(sandboxKey{}).(*sandboxState)
	return sb
}

func withSandbox(ctx context.Context, root string, unsafe bool, log func(string)) (context.Context, func(), error) {
	noop := func() {}
	if unsafe {
		log("vxaudit: mutant sandbox: off (-unsafe-inplace): mutated tests run in your checkout and can modify or delete it")
		return ctx, noop, nil
	}
	overlayErr := errors.New("copy mode forced")
	if !forceCopy && hostenv.From(ctx).Get("VXAUDIT_SANDBOX_FORCE") != "copy" {
		overlayErr = probeSandbox(ctx, root)
	}
	if overlayErr == nil {
		log("vxaudit: mutant sandbox: overlay (user and mount namespace)")
		return context.WithValue(ctx, sandboxKey{}, &sandboxState{mode: modeOverlay}), noop, nil
	}
	base, err := os.MkdirTemp("", "vxaudit-copy-")
	if err != nil {
		return ctx, noop, fmt.Errorf("cannot sandbox mutated tests: overlay: %v; copy: %v; pass -unsafe-inplace to run them in your checkout", overlayErr, err)
	}
	sb := &sandboxState{mode: modeCopy, base: base, tmpl: map[string]*template{}, free: map[string][]*lane{}}
	cleanup := func() { removeTree(base) }
	if _, err := sb.template(moduleRoot(root)); err != nil {
		cleanup()
		return ctx, noop, fmt.Errorf("cannot sandbox mutated tests: overlay: %v; copy: %v; pass -unsafe-inplace to run them in your checkout", overlayErr, err)
	}
	log(fmt.Sprintf("vxaudit: mutant sandbox: private copy of the module per worker, reset after each test run (overlay unavailable: %v; %s)", firstLine(overlayErr.Error()), sb.copyKind()))
	return context.WithValue(ctx, sandboxKey{}, sb), cleanup, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func (sb *sandboxState) copyKind() string {
	switch sb.reflink.Load() {
	case 1:
		return "reflink"
	case 2:
		return "plain copy"
	}
	return "reflink when the filesystem allows, else plain copy"
}

func (sb *sandboxState) template(root string) (string, error) {
	sb.mu.Lock()
	t := sb.tmpl[root]
	if t == nil {
		t = &template{}
		sb.tmpl[root] = t
	}
	sb.mu.Unlock()
	t.once.Do(func() {
		t.dir = filepath.Join(sb.base, fmt.Sprintf("tmpl-%x", sha256.Sum256([]byte(root)))[:20])
		var size int64
		t.err = copyModuleTree(root, t.dir, &size, false, nil, true)
	})
	return t.dir, t.err
}

func (sb *sandboxState) acquire(dir string) (*lane, string, error) {
	root := moduleRoot(dir)
	tmpl, err := sb.template(root)
	if err != nil {
		return nil, "", err
	}
	sb.mu.Lock()
	var l *lane
	if free := sb.free[root]; len(free) > 0 {
		l, sb.free[root] = free[len(free)-1], free[:len(free)-1]
	}
	sb.mu.Unlock()
	if l == nil {
		l = &lane{root: filepath.Join(sb.base, fmt.Sprintf("lane-%d", sb.counter.Add(1))), tmpl: tmpl, sb: sb, modRoot: root}
		var size int64
		if err := copyModuleTree(tmpl, l.root, &size, true, &sb.reflink, false); err != nil {
			removeTree(l.root)
			return nil, "", err
		}
		if err := l.snapshot("."); err != nil {
			removeTree(l.root)
			return nil, "", err
		}
		if tr, err := newTracker(l.root); err == nil {
			if tr.watchTree(".") == nil {
				l.tr = tr
			} else {
				tr.close()
			}
		}
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil, "", err
	}
	return l, filepath.Join(l.root, rel), nil
}

func (sb *sandboxState) release(l *lane) {
	if err := l.reset(); err != nil {
		l.drop()
		removeTree(l.root)
		return
	}
	sb.mu.Lock()
	sb.free[l.modRoot] = append(sb.free[l.modRoot], l)
	sb.mu.Unlock()
}

type entry struct {
	mode  fs.FileMode
	size  int64
	stamp int64
	ino   uint64
	link  string
}

type lane struct {
	sb      *sandboxState
	root    string
	tmpl    string
	modRoot string
	snap    map[string]entry
	kids    map[string][]string
	tr      *tracker
}

func (l *lane) drop() {
	if l.tr != nil {
		l.tr.close()
		l.tr = nil
	}
}

func (l *lane) reset() error {
	if l.tr == nil {
		return l.resetDir(".")
	}
	dirty, overflow := l.tr.drain()
	if overflow {
		l.tr.close()
		l.tr = nil
		return l.resetDir(".")
	}
	paths := make([]string, 0, len(dirty))
	for p := range dirty {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if err := l.resetPath(p); err != nil {
			return err
		}
	}
	for _, p := range paths {
		if want, ok := l.snap[p]; ok && want.mode.IsDir() {
			if err := l.tr.watchTree(p); err != nil {
				l.tr.close()
				l.tr = nil
				return l.resetDir(".")
			}
		}
	}
	l.tr.drain()
	return nil
}

func (l *lane) resetPath(rel string) error {
	if rel == "." {
		return l.resetShallow(".")
	}
	l.tr.forget(rel)
	if _, known := l.snap[rel]; !known {
		removeTree(filepath.Join(l.root, rel))
		return nil
	}
	return l.resetEntry(rel)
}

func (l *lane) resetShallow(rel string) error {
	path := filepath.Join(l.root, rel)
	want := l.snap[rel]
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return l.restore(rel)
	}
	if info.Mode().Perm()&0o700 != 0o700 {
		if err := os.Chmod(path, want.mode.Perm()|0o700); err != nil {
			return err
		}
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(ents))
	for _, e := range ents {
		child := filepath.Join(rel, e.Name())
		seen[e.Name()] = true
		known, ok := l.snap[child]
		switch {
		case !ok:
			removeTree(filepath.Join(l.root, child))
		case known.mode.IsDir():
			if !e.IsDir() {
				if err := l.restore(child); err != nil {
					return err
				}
			}
		default:
			if err := l.resetEntry(child); err != nil {
				return err
			}
		}
	}
	for _, name := range l.kids[rel] {
		if !seen[name] {
			if err := l.restore(filepath.Join(rel, name)); err != nil {
				return err
			}
		}
	}
	if info.Mode().Perm() != want.mode.Perm() {
		return os.Chmod(path, want.mode.Perm())
	}
	return nil
}

func (l *lane) snapshot(rel string) error {
	if l.snap == nil {
		l.snap, l.kids = map[string]entry{}, map[string][]string{}
	}
	return filepath.WalkDir(filepath.Join(l.root, rel), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(l.root, path)
		e := entry{mode: info.Mode(), size: info.Size()}
		e.stamp, e.ino = fileStamp(info)
		switch {
		case info.IsDir():
			e.size, e.stamp, e.ino = 0, 0, 0
			var names []string
			ents, err := os.ReadDir(path)
			if err != nil {
				return err
			}
			for _, c := range ents {
				names = append(names, c.Name())
			}
			l.kids[r] = names
		case info.Mode()&fs.ModeSymlink != 0:
			e.link, _ = os.Readlink(path)
		}
		l.snap[r] = e
		return nil
	})
}

func (l *lane) restore(rel string) error {
	dst := filepath.Join(l.root, rel)
	removeTree(dst)
	var size int64
	if err := copyModuleTree(filepath.Join(l.tmpl, rel), dst, &size, true, &l.sb.reflink, false); err != nil {
		return err
	}
	return l.snapshot(rel)
}

func (l *lane) resetDir(rel string) error {
	path := filepath.Join(l.root, rel)
	want := l.snap[rel]
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return l.restore(rel)
	}
	if info.Mode().Perm()&0o700 != 0o700 {
		if err := os.Chmod(path, want.mode.Perm()|0o700); err != nil {
			return err
		}
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(ents))
	for _, e := range ents {
		child := filepath.Join(rel, e.Name())
		seen[e.Name()] = true
		if _, known := l.snap[child]; !known {
			removeTree(filepath.Join(l.root, child))
			continue
		}
		if err := l.resetEntry(child); err != nil {
			return err
		}
	}
	for _, name := range l.kids[rel] {
		if !seen[name] {
			if err := l.restore(filepath.Join(rel, name)); err != nil {
				return err
			}
		}
	}
	if info.Mode().Perm() != want.mode.Perm() {
		return os.Chmod(path, want.mode.Perm())
	}
	return nil
}

func (l *lane) resetEntry(rel string) error {
	want := l.snap[rel]
	info, err := os.Lstat(filepath.Join(l.root, rel))
	if err != nil {
		return l.restore(rel)
	}
	switch {
	case want.mode.IsDir():
		if !info.IsDir() {
			return l.restore(rel)
		}
		return l.resetDir(rel)
	case want.mode&fs.ModeSymlink != 0:
		if info.Mode()&fs.ModeSymlink == 0 {
			return l.restore(rel)
		}
		if to, err := os.Readlink(filepath.Join(l.root, rel)); err != nil || to != want.link {
			return l.restore(rel)
		}
	default:
		stamp, ino := fileStamp(info)
		if !info.Mode().IsRegular() || info.Mode() != want.mode || info.Size() != want.size || stamp != want.stamp || ino != want.ino {
			return l.restore(rel)
		}
	}
	return nil
}

func copyModuleTree(src, dst string, size *int64, clone bool, kind *atomic.Int32, link bool) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			if rel != "." && copySkip[d.Name()] {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			to, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(to, target)
		case info.Mode().IsRegular():
			*size += info.Size()
			if *size > copyLimitBytes {
				return errors.New("the module is larger than 2 GiB, too big to copy for every test run")
			}
			if link && os.Link(path, target) == nil {
				return nil
			}
			return copyFile(path, target, info.Mode().Perm(), clone, kind)
		}
		return nil
	})
}

func copyFile(src, dst string, mode fs.FileMode, clone bool, kind *atomic.Int32) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode|0o200)
	if err != nil {
		return err
	}
	defer out.Close()
	if clone && kind != nil && kind.Load() != 2 {
		if reflink(out, in) == nil {
			kind.CompareAndSwap(0, 1)
			return os.Chmod(dst, mode)
		}
		kind.CompareAndSwap(0, 2)
		kind.CompareAndSwap(1, 2)
	}
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

func removeTree(dir string) {
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			os.Chmod(path, 0o700)
		}
		return nil
	})
	os.RemoveAll(dir)
}

func moduleRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}
