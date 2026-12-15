package resultcache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// View is what a set of inputs was at one moment, with the entries of the directories among them.
type View struct {
	ins    []Input
	hashes []string
	dirs   map[string]map[string]entryView
}

type entryView struct {
	text string
	time time.Time
}

// View takes the state of ins now.
func (s Results) View(ins []Input) (View, error) {
	v := View{ins: ins, dirs: map[string]map[string]entryView{}}
	var err error
	if v.hashes, err = s.hashInputs(ins); err != nil {
		return View{}, err
	}
	for _, in := range ins {
		if in.Op == "getenv" || v.dirs[in.Name] != nil {
			continue
		}
		p := filepath.Join(s.Root, filepath.FromSlash(in.Name))
		entries, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		dir := map[string]entryView{}
		for _, e := range entries {
			text, err := entryText(p, e, true)
			info, ierr := e.Info()
			if errors.Is(err, fs.ErrNotExist) || errors.Is(ierr, fs.ErrNotExist) {
				continue
			}
			if err := errors.Join(err, ierr); err != nil {
				return View{}, err
			}
			dir[e.Name()] = entryView{text, info.ModTime()}
		}
		v.dirs[in.Name] = dir
	}
	return v, nil
}

// OnlyScratchGone reports whether all that differs in the later view of the same inputs is that entries written since
// began are gone from directories: the scratch files of tests that ran then, and no edit by anyone else.
func (v View) OnlyScratchGone(later View, began time.Time) bool {
	for i, in := range v.ins {
		if v.hashes[i] == later.hashes[i] {
			continue
		}
		was, is := v.dirs[in.Name], later.dirs[in.Name]
		if was == nil || is == nil {
			return false
		}
		for name, e := range is {
			if was[name].text != e.text {
				return false
			}
		}
		for name, e := range was {
			if _, ok := is[name]; !ok && e.time.Before(began) {
				return false
			}
		}
	}
	return true
}
