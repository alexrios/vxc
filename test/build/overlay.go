package build

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

func join(dir, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(dir, name)
}

func (in Instrument) overlaid(p Package) (Package, map[string]string, bool, error) {
	if len(in.Overlay) == 0 {
		return p, nil, false, nil
	}
	origin := map[string]string{}
	touched := false
	swap := func(names []string) ([]string, error) {
		out := make([]string, 0, len(names))
		for _, n := range names {
			src := filepath.Join(p.Dir, n)
			repl, ok := in.Overlay[src]
			touched = touched || ok
			switch {
			case !ok:
				out = append(out, n)
			case repl == "":
			case !filepath.IsAbs(repl) || filepath.Base(repl) != filepath.Base(src):
				return nil, fmt.Errorf("%w: overlay replacement %q is not an absolute path with the base name of %q", ErrUnsupported, repl, src)
			default:
				origin[repl] = src
				out = append(out, repl)
			}
		}
		return out, nil
	}
	var err error
	known := slices.Concat(p.GoFiles, p.TestGoFiles, p.XTestGoFiles, p.CgoFiles)
	if p.GoFiles, err = swap(slices.Clone(p.GoFiles)); err != nil {
		return p, nil, false, err
	}
	for _, src := range in.added(p.Dir, known) {
		repl := in.Overlay[src]
		if !filepath.IsAbs(repl) || filepath.Base(repl) != filepath.Base(src) {
			return p, nil, false, fmt.Errorf("%w: overlay replacement %q is not an absolute path with the base name of %q", ErrUnsupported, repl, src)
		}
		origin[repl] = src
		p.GoFiles = append(p.GoFiles, repl)
		touched = true
	}
	if p.TestGoFiles, err = swap(slices.Clone(p.TestGoFiles)); err != nil {
		return p, nil, false, err
	}
	if p.XTestGoFiles, err = swap(slices.Clone(p.XTestGoFiles)); err != nil {
		return p, nil, false, err
	}
	for _, n := range p.CgoFiles {
		if _, ok := in.Overlay[filepath.Join(p.Dir, n)]; ok {
			return p, nil, false, fmt.Errorf("%w: -overlay of a cgo file", ErrUnsupported)
		}
	}
	return p, origin, touched, nil
}

func (in Instrument) overlayFiles(dir string, names []string) ([]string, map[string]string, error) {
	files := abs(dir, names)
	if len(in.Overlay) == 0 {
		return files, nil, nil
	}
	origin := map[string]string{}
	out := files[:0:0]
	for _, src := range files {
		repl, ok := in.Overlay[src]
		switch {
		case !ok:
			out = append(out, src)
		case repl == "":
		case !filepath.IsAbs(repl) || filepath.Base(repl) != filepath.Base(src):
			return nil, nil, fmt.Errorf("%w: overlay replacement %q is not an absolute path with the base name of %q", ErrUnsupported, repl, src)
		default:
			origin[repl] = src
			out = append(out, repl)
		}
	}
	for _, src := range in.added(dir, names) {
		repl := in.Overlay[src]
		if !filepath.IsAbs(repl) || filepath.Base(repl) != filepath.Base(src) {
			return nil, nil, fmt.Errorf("%w: overlay replacement %q is not an absolute path with the base name of %q", ErrUnsupported, repl, src)
		}
		origin[repl] = src
		out = append(out, repl)
	}
	return out, origin, nil
}

func (in Instrument) added(dir string, known []string) []string {
	var out []string
	for src, repl := range in.Overlay {
		name := filepath.Base(src)
		if repl == "" || filepath.Dir(src) != dir || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || slices.Contains(known, name) {
			continue
		}
		out = append(out, src)
	}
	slices.Sort(out)
	return out
}

func (b *Batch) overlayReachesDependency(in Instrument, dir string) bool {
	if len(in.Overlay) == 0 || b == nil || b.sched != nil {
		return false
	}
	for src := range in.Overlay {
		if d := filepath.Dir(src); d != dir {
			for _, l := range b.deps {
				if l.Dir == d {
					return true
				}
			}
		}
	}
	return false
}
