package compat

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SuppressEntry is one suppress: item of gorgon.yml: a file:line location and the operators silenced there, all of them when none is named.
type SuppressEntry struct {
	Location  string
	Operators []string
}

type suppressKey struct {
	file string
	line int
}

func (g Gorgon) projectRoot() string {
	if g.Base != "" {
		if filepath.IsAbs(g.Base) {
			return filepath.Clean(g.Base)
		}
		return filepath.Join(g.Root, g.Base)
	}
	for _, marker := range []string{"go.work", "go.mod"} {
		for dir := g.Root; ; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return g.Root
}

func (g Gorgon) suppressions() map[suppressKey]map[string]map[int]bool {
	if len(g.Suppress) == 0 {
		return nil
	}
	root := g.projectRoot()
	out := map[suppressKey]map[string]map[int]bool{}
	for _, e := range g.Suppress {
		loc := strings.TrimSpace(e.Location)
		cut := strings.LastIndex(loc, ":")
		if cut < 0 {
			continue
		}
		line, err := strconv.Atoi(loc[cut+1:])
		if err != nil {
			continue
		}
		file := loc[:cut]
		if !filepath.IsAbs(file) {
			file = filepath.Join(root, file)
		}
		key := suppressKey{filepath.Clean(file), line}
		if out[key] == nil {
			out[key] = map[string]map[int]bool{}
		}
		if len(e.Operators) == 0 {
			out[key][""] = map[int]bool{0: true}
			continue
		}
		for _, op := range e.Operators {
			name, col, _ := strings.Cut(strings.TrimSpace(op), ":")
			if name == "" {
				continue
			}
			c, _ := strconv.Atoi(col)
			if out[key][name] == nil {
				out[key][name] = map[int]bool{}
			}
			out[key][name][c] = true
		}
	}
	return out
}

func (g Gorgon) suppressed(m Mutant, silenced map[suppressKey]map[string]map[int]bool) bool {
	if len(silenced) == 0 {
		return false
	}
	file := m.File
	if !filepath.IsAbs(file) {
		file = filepath.Join(g.Root, file)
	}
	ops := silenced[suppressKey{filepath.Clean(file), m.Line}]
	if ops == nil {
		return false
	}
	if ops[""][0] {
		return true
	}
	cols := ops[GorgonOperator(m.Operator)]
	return cols[0] || cols[m.Column]
}
