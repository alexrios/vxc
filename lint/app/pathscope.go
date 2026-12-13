package app

import (
	"path/filepath"
	"slices"

	"github.com/versatile-sh/vxc/kit/port"
)

// pathScope keeps what lies under the directories named on the command line; the zero value keeps everything.
type pathScope struct{ dirs []string }

func (s pathScope) on() bool { return len(s.dirs) > 0 }

func (s pathScope) has(path string) bool {
	if !s.on() {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(s.dirs, func(d string) bool { return within(d, abs) })
}

func (s pathScope) keeper(next func(string) bool) func(string) bool {
	if !s.on() {
		return next
	}
	return func(p string) bool { return s.has(p) && next(p) }
}

func (s pathScope) findings(fs []port.Finding) []port.Finding {
	if !s.on() {
		return fs
	}
	return slices.DeleteFunc(slices.Clone(fs), func(f port.Finding) bool { return !s.has(f.Pos.Filename) })
}

func commonDir(dirs []string) string {
	common := filepath.Clean(dirs[0])
	for _, d := range dirs[1:] {
		for !within(common, filepath.Clean(d)) {
			parent := filepath.Dir(common)
			if parent == common {
				break
			}
			common = parent
		}
	}
	return common
}
