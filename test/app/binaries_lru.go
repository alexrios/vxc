package app

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	keptVersions = 4
	keptBytes    = 4 << 30
	recentFor    = time.Hour
)

func (b binaries) trim(limit int64) {
	if b == "" {
		return
	}
	pkgs, err := os.ReadDir(string(b))
	if err != nil {
		return
	}
	type old struct {
		dir string
		version
	}
	shared, err := sharedEntries(string(b))
	if err != nil {
		return
	}
	var total int64
	for _, f := range shared {
		total += f.size
	}
	var evictable []old
	for _, p := range pkgs {
		if !p.IsDir() || strings.HasPrefix(p.Name(), ".") {
			continue
		}
		dir := filepath.Join(string(b), p.Name())
		for i, v := range versions(dir, "") {
			total += v.size
			if i > 0 {
				evictable = append(evictable, old{dir, v})
			}
		}
	}
	all := make([]evictee, 0, len(evictable)+len(shared))
	for _, e := range evictable {
		all = append(all, evictee{e.used, e.size, func() { drop(e.dir, e.name) }})
	}
	for _, f := range shared {
		all = append(all, evictee{f.used, f.size, func() { evictFile(f.path) }})
	}
	slices.SortFunc(all, func(x, y evictee) int { return x.used.Compare(y.used) })
	for _, e := range all {
		if total <= limit || time.Since(e.used) < recentFor {
			return
		}
		e.evict()
		total -= e.size
	}
}

type evictee struct {
	used  time.Time
	size  int64
	evict func()
}

type sharedFile struct {
	path string
	version
}

func sharedEntries(bin string) ([]sharedFile, error) {
	root := filepath.Dir(bin)
	if filepath.Base(root) != "vxtest" {
		return nil, nil
	}
	out, err := regularFiles(filepath.Join(root, "vet"))
	if err != nil {
		return nil, err
	}
	slots, err := os.ReadDir(filepath.Join(root, "obj"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, sl := range slots {
		if !sl.IsDir() {
			continue
		}
		files, err := regularFiles(filepath.Join(root, "obj", sl.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

func regularFiles(dir string) ([]sharedFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []sharedFile
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "trim.txt" {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			out = append(out, sharedFile{filepath.Join(dir, e.Name()), version{e.Name(), info.ModTime(), info.Size()}})
		}
	}
	return out, nil
}

func evictFile(path string) {
	gone := filepath.Join(filepath.Dir(path), ".evict-"+strconv.FormatInt(time.Now().UnixNano(), 36)+"-"+filepath.Base(path))
	if os.Rename(path, gone) == nil {
		_ = os.Remove(gone)
	}
}

type version struct {
	name string
	used time.Time
	size int64
}

func versions(dir, newest string) []version {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var vs []version
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasSuffix(n, inertSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		vs = append(vs, version{n, info.ModTime(), info.Size()})
	}
	slices.SortFunc(vs, func(x, y version) int {
		switch {
		case x.name == newest:
			return -1
		case y.name == newest:
			return 1
		}
		return cmp.Or(y.used.Compare(x.used), strings.Compare(x.name, y.name))
	})
	return vs
}

func drop(dir, name string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.Remove(name)
	_ = root.Remove(name + inertSuffix)
}

func touch(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}
