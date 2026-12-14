package app

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/gitdiff"
)

var (
	openAt = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^(?:os\.(?:Open|OpenFile|ReadFile|ReadDir|Stat|Lstat|DirFS)|ioutil\.(?:ReadFile|ReadDir))\(\s*("(?:[^"\\]|\\.)*"|` + "`[^`]*`" + `)`)
	})
	pathsAt = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^Paths:\s*\[\]string\{([^}]*)\}`) })
	joinAt  = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^filepath\.Join\(((?:\s*"(?:[^"\\]|\\.)*"\s*,?)+)\)`)
	})
	quoted    = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`"(?:[^"\\]|\\.)*"`) })
	minPruned = 17
)

func testInputs(universe []*load.Package) map[string][]string {
	out := map[string][]string{}
	for _, p := range universe {
		for _, abs := range literalFiles(p) {
			if !slices.Contains(out[abs], p.ImportPath) {
				out[abs] = append(out[abs], p.ImportPath)
			}
		}
	}
	return out
}

func literalFiles(p *load.Package) []string {
	var out []string
	for _, f := range slices.Concat(p.TestGoFiles, p.XTestGoFiles) {
		src, err := os.ReadFile(filepath.Join(p.Dir, f))
		if err != nil {
			continue
		}
		for _, lit := range literalPaths(string(src)) {
			out = append(out, filepath.Clean(filepath.Join(p.Dir, filepath.FromSlash(lit))))
		}
	}
	return out
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func nextToken(src string, from int, tok string) int {
	for from <= len(src) {
		i := strings.Index(src[from:], tok)
		if i < 0 {
			return -1
		}
		i += from
		if i == 0 || !wordByte(src[i-1]) {
			return i
		}
		from = i + 1
	}
	return -1
}

func anchoredMatches(src string, re *regexp.Regexp, toks ...string) [][]string {
	next := make([]int, len(toks))
	for i, t := range toks {
		next[i] = nextToken(src, 0, t)
	}
	var out [][]string
	end := 0
	for {
		best := -1
		for i, n := range next {
			if n >= 0 && n < end {
				next[i] = nextToken(src, end, toks[i])
				n = next[i]
			}
			if n >= 0 && (best < 0 || n < next[best]) {
				best = i
			}
		}
		if best < 0 {
			return out
		}
		at := next[best]
		if m := re.FindStringSubmatch(src[at:]); m != nil {
			out = append(out, m)
			end = at + len(m[0])
		} else {
			end = at + 1
		}
		next[best] = nextToken(src, max(end, at+1), toks[best])
	}
}

func literalPaths(src string) []string {
	var out []string
	for _, m := range anchoredMatches(src, openAt(), "os.", "ioutil.") {
		if s, err := strconv.Unquote(m[1]); err == nil && s != "" && !filepath.IsAbs(s) {
			out = append(out, s)
		}
	}
	for _, m := range anchoredMatches(src, pathsAt(), "Paths:") {
		for _, q := range quoted().FindAllString(m[1], -1) {
			if p, err := strconv.Unquote(q); err == nil && p != "" && !filepath.IsAbs(p) {
				out = append(out, p)
			}
		}
	}
	for _, m := range anchoredMatches(src, joinAt(), "filepath.Join(") {
		var parts []string
		for _, q := range quoted().FindAllString(m[1], -1) {
			if s, err := strconv.Unquote(q); err == nil {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 && !filepath.IsAbs(parts[0]) {
			out = append(out, filepath.Join(parts...))
		}
	}
	return out
}

func bumps(ctx context.Context, diff gitdiff.Diff) map[string][]string {
	out := map[string][]string{}
	changed := map[string]bool{}
	for _, c := range diff.Changes {
		changed[c.Path] = true
	}
	for _, c := range diff.Changes {
		if c.Deleted {
			continue
		}
		switch filepath.Base(c.Path) {
		case "go.mod":
			if mods, ok := changedModules(ctx, diff, c.Path, moduleDelta); ok {
				out[c.Path] = mods
			}
		case "go.sum":
			if changed[filepath.Join(filepath.Dir(c.Path), "go.mod")] {
				continue
			}
			goMod, _ := os.ReadFile(filepath.Join(filepath.Dir(c.Path), "go.mod"))
			delta := func(before, after []byte) ([]string, bool) { return sumUsedDelta(before, after, goMod) }
			if mods, ok := changedModules(ctx, diff, c.Path, delta); ok {
				out[c.Path] = mods
			}
		}
	}
	return out
}

func changedModules(ctx context.Context, diff gitdiff.Diff, file string, delta func(before, after []byte) ([]string, bool)) ([]string, bool) {
	rel, err := filepath.Rel(diff.Root, file)
	if err != nil {
		return nil, false
	}
	old, err := gitdiff.Show(ctx, diff.Root, diff.Rev, rel)
	if err != nil {
		return nil, false
	}
	cur, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	return delta([]byte(old), cur)
}

func sumUsedDelta(before, after, goMod []byte) ([]string, bool) {
	all, ok := sumDelta(before, after)
	f, err := modfile.Parse("go.mod", goMod, nil)
	if !ok || err != nil || f.Go == nil {
		return all, ok
	}
	if minor, err := strconv.Atoi(strings.Split(strings.TrimPrefix(f.Go.Version, "1."), ".")[0]); err != nil || minor < minPruned {
		return all, ok
	}
	used := map[string]bool{}
	for _, r := range f.Require {
		used[r.Mod.Path+" "+r.Mod.Version] = true
	}
	replaced := map[string]bool{}
	for _, r := range f.Replace {
		replaced[r.Old.Path] = true
	}
	changed := func(b []byte) map[string]bool {
		m := map[string]bool{}
		for l := range strings.SplitSeq(string(b), "\n") {
			if g := strings.Fields(l); len(g) == 3 {
				m[l] = true
			}
		}
		return m
	}
	a, b := changed(before), changed(after)
	out := []string{}
	for _, side := range []struct{ x, y map[string]bool }{{a, b}, {b, a}} {
		for l := range side.x {
			if side.y[l] {
				continue
			}
			g := strings.Fields(l)
			if used[g[0]+" "+strings.TrimSuffix(g[1], "/go.mod")] || replaced[g[0]] {
				out = append(out, g[0])
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), true
}

func sumDelta(before, after []byte) ([]string, bool) {
	lines := func(b []byte) map[string]bool {
		m := map[string]bool{}
		for l := range strings.SplitSeq(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 3 {
				m[l] = true
			}
		}
		return m
	}
	a, b := lines(before), lines(after)
	mods := map[string]bool{}
	for _, side := range []struct{ x, y map[string]bool }{{a, b}, {b, a}} {
		for l := range side.x {
			if !side.y[l] {
				mods[strings.Fields(l)[0]] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(mods)), true
}

func moduleDelta(before, after []byte) ([]string, bool) {
	a, errA := modfile.Parse("go.mod", before, nil)
	b, errB := modfile.Parse("go.mod", after, nil)
	if errA != nil || errB != nil || a.Module == nil || b.Module == nil || a.Go == nil || b.Go == nil {
		return nil, false
	}
	minor, err := strconv.Atoi(strings.Split(strings.TrimPrefix(b.Go.Version, "1."), ".")[0])
	if err != nil || minor < minPruned || a.Module.Mod != b.Module.Mod || a.Go.Version != b.Go.Version || toolchain(a) != toolchain(b) {
		return nil, false
	}
	if !slices.EqualFunc(a.Godebug, b.Godebug, func(x, y *modfile.Godebug) bool { return x.Key == y.Key && x.Value == y.Value }) ||
		!slices.EqualFunc(a.Tool, b.Tool, func(x, y *modfile.Tool) bool { return x.Path == y.Path }) ||
		!slices.EqualFunc(a.Ignore, b.Ignore, func(x, y *modfile.Ignore) bool { return x.Path == y.Path }) {
		return nil, false
	}
	changed := map[string]bool{}
	versions := func(f *modfile.File) map[string]string {
		m := map[string]string{}
		for _, r := range f.Require {
			m[r.Mod.Path] = r.Mod.Version
		}
		return m
	}
	for k := range diffKeys(versions(a), versions(b)) {
		changed[k] = true
	}
	replaces := func(f *modfile.File) map[string]string {
		m := map[string]string{}
		for _, r := range f.Replace {
			m[r.Old.Path+"@"+r.Old.Version] = r.New.Path + "@" + r.New.Version
		}
		return m
	}
	for k := range diffKeys(replaces(a), replaces(b)) {
		changed[strings.Split(k, "@")[0]] = true
	}
	excludes := func(f *modfile.File) map[string]string {
		m := map[string]string{}
		for _, e := range f.Exclude {
			m[e.Mod.Path+"@"+e.Mod.Version] = ""
		}
		return m
	}
	for k := range diffKeys(excludes(a), excludes(b)) {
		changed[strings.Split(k, "@")[0]] = true
	}
	return slices.Sorted(maps.Keys(changed)), true
}

func diffKeys(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			out[k] = true
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out[k] = true
		}
	}
	return out
}

func toolchain(f *modfile.File) string {
	if f.Toolchain == nil {
		return ""
	}
	return f.Toolchain.Name
}
