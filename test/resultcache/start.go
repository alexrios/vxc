package resultcache

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

const startEntries = 4096

// Start is the moment a test began, with the names that its package directory, the testdata below it, the repository root
// and .git, where git makes and removes its lock, held then.
type Start struct {
	at   time.Time
	dirs map[string]map[string]bool
	own  map[string]bool
	end  time.Time
}

const endSlack = 25 * time.Millisecond

// Wrote returns b for a run that ended at end and is known to have written the paths itself: what it left in them is the
// state the next run starts from, as under go test. A later change is someone else's.
func (b Start) Wrote(paths []string, end time.Time) Start {
	b.own, b.end = map[string]bool{}, end
	for _, p := range paths {
		for ; p != "." && p != "/" && !b.own[p]; p = path.Dir(p) {
			b.own[p] = true
		}
	}
	return b
}

// Begin takes the Start, at time at, of a test that is about to run in dir.
func (s Results) Begin(dir string, at time.Time) Start {
	b := Start{dirs: map[string]map[string]bool{}}
	n := 0
	var list func(dir string, all bool)
	list = func(dir string, all bool) {
		rel, ok := s.rel(dir)
		if !ok || n > startEntries {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		names := make(map[string]bool, len(entries))
		for _, e := range entries {
			names[e.Name()] = true
		}
		b.dirs[rel] = names
		n += len(entries)
		for _, e := range entries {
			if e.IsDir() && (all || e.Name() == "testdata") {
				list(filepath.Join(dir, e.Name()), true)
			}
		}
	}
	list(dir, false)
	if dir != s.Root {
		list(s.Root, false)
	}
	list(filepath.Join(s.Root, gitDir), false)
	b.at = at
	return b
}

func (s Results) changed(ins []Input, start Start) string {
	for _, in := range ins {
		if in.Op == "getenv" || in.Op == "chdir" || in.Op == opIgnored {
			continue
		}
		p := filepath.Join(s.Root, filepath.FromSlash(in.Name))
		info, err := os.Stat(p)
		switch {
		case err != nil:
			if !start.own[in.Name] && s.removed(in.Name, start) {
				return in.Name
			}
		case !info.IsDir():
			since := start.at
			if start.own[in.Name] {
				since = start.end.Add(endSlack)
			}
			if cache.ChangedSince(p, since) {
				return in.Name
			}
		case in.Op == "open" || in.Op == opRead || in.Op == "stat":
			if was, ok := start.dirs[in.Name]; ok && !start.sameNames(in.Name, p, was) {
				return in.Name
			}
		}
	}
	return ""
}

func (s Results) removed(name string, start Start) bool {
	for dir, base := path.Dir(name), path.Base(name); ; dir, base = path.Dir(dir), path.Base(dir) {
		p := filepath.Join(s.Root, filepath.FromSlash(dir))
		if info, err := os.Stat(p); err != nil || !info.IsDir() {
			if dir == "." || strings.HasPrefix(dir, "/") {
				return true
			}
			continue
		}
		if was, ok := start.dirs[dir]; ok {
			return was[base]
		}
		return cache.ChangedSince(p, start.at)
	}
}

func (b Start) sameNames(name, dir string, was map[string]bool) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	kept := 0
	for _, e := range entries {
		switch {
		case was[e.Name()]:
			kept++
		case !b.own[path.Join(name, e.Name())]:
			return false
		}
	}
	return kept == len(was)
}
