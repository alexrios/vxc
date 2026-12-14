package selecttest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// Record runs every test of the module in dir alone, under coverage, and returns the map of the blocks each test covers.
// A package whose tests do not build is left out of the map, so selection treats it as new and always runs it.
func Record(ctx context.Context, dir string, patterns []string) (Map, error) {
	pkgs, err := loadPackages(ctx, dir, patterns)
	if err != nil {
		return Map{}, err
	}
	digests, err := digestFiles(dir)
	if err != nil {
		return Map{}, err
	}
	base, clean := gitState(ctx, dir)
	tmp, err := os.MkdirTemp("", "vxaudit-select-")
	if err != nil {
		return Map{}, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	rec, err := newRecorder(dir, tmp, pkgs)
	if err != nil {
		return Map{}, err
	}
	m := Map{Version: MapVersion, Base: base, Clean: clean, Digests: digests}
	for i, p := range pkgs {
		if !hasTests(p) {
			continue
		}
		pkg, err := rec.pkg(ctx, i, p)
		if errors.Is(err, errBuildTests) {
			continue
		}
		if err != nil {
			return Map{}, err
		}
		m.Packages = append(m.Packages, pkg)
	}
	sort.Slice(m.Packages, func(i, j int) bool { return m.Packages[i].Path < m.Packages[j].Path })
	m.Dead = rec.dead()
	return m, nil
}

var errBuildTests = errors.New("tests do not build")

func hasTests(p golist.Package) bool {
	return len(p.TestGoFiles)+len(p.XTestGoFiles) > 0
}

func gitState(ctx context.Context, dir string) (string, bool) {
	head, err := run(ctx, dir, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", false
	}
	status, err := run(ctx, dir, "git", "status", "--porcelain", "--", ".")
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(head)), strings.TrimSpace(string(status)) == ""
}

type recorder struct {
	dir   string
	tmp   string
	dirs  map[string]string
	cover string
	seen  map[Block]bool
	hit   map[Block]bool
}

func newRecorder(dir, tmp string, pkgs []golist.Package) (recorder, error) {
	r := recorder{dir: dir, tmp: tmp, dirs: map[string]string{}, seen: map[Block]bool{}, hit: map[Block]bool{}}
	var paths []string
	for _, p := range pkgs {
		rel, err := filepath.Rel(dir, p.Dir)
		if err != nil {
			return recorder{}, fmt.Errorf("package %s: %w", p.ImportPath, err)
		}
		r.dirs[p.ImportPath] = filepath.ToSlash(rel)
		if len(p.GoFiles) > 0 {
			paths = append(paths, p.ImportPath)
		}
	}
	r.cover = strings.Join(paths, ",")
	return r, nil
}

func (r recorder) pkg(ctx context.Context, i int, p golist.Package) (Package, error) {
	bin := filepath.Join(r.tmp, fmt.Sprintf("pkg%d.test", i))
	if _, err := run(ctx, r.dir, "go", "test", "-c", "-cover", "-covermode=set", "-coverpkg="+r.cover, "-o", bin, p.ImportPath); err != nil {
		return Package{}, fmt.Errorf("build tests of %s: %w: %w", p.ImportPath, errBuildTests, err)
	}
	build, err := overheadMS(ctx, r.dir, p.ImportPath)
	if err != nil {
		return Package{}, err
	}
	start := time.Now()
	names, err := listTests(ctx, bin, p.Dir)
	if err != nil {
		return Package{}, err
	}
	out := Package{Path: p.ImportPath, Dir: r.dirs[p.ImportPath], BuildMS: build, StartupMS: time.Since(start).Milliseconds()}
	for j, name := range names {
		t, err := r.test(ctx, bin, p.Dir, fmt.Sprintf("pkg%d-%d", i, j), name)
		if err != nil {
			return Package{}, err
		}
		out.Tests = append(out.Tests, t)
	}
	return out, nil
}

func listTests(ctx context.Context, bin, pkgDir string) ([]string, error) {
	out, err := run(ctx, pkgDir, bin, "-test.list=.")
	if err != nil {
		return nil, fmt.Errorf("list tests of %s: %w", bin, err)
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); isTestName(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func isTestName(name string) bool {
	if strings.ContainsAny(name, " \t.") {
		return false
	}
	return strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Fuzz") || strings.HasPrefix(name, "Example")
}

func (r recorder) test(ctx context.Context, bin, pkgDir, tag, name string) (Test, error) {
	profile := filepath.Join(r.tmp, tag+".cov")
	pattern := "^" + regexp.QuoteMeta(name) + "$"
	start := time.Now()
	_, _ = run(ctx, pkgDir, bin, "-test.run="+pattern, "-test.count=1", "-test.coverprofile="+profile)
	wall := time.Since(start).Milliseconds()
	blocks, err := readProfile(profile)
	if err != nil {
		return Test{}, fmt.Errorf("coverage of %s: %w", name, err)
	}
	return Test{Name: name, Blocks: r.covered(blocks), WallMS: wall}, nil
}

func (r recorder) covered(blocks []profileBlock) []Block {
	out := []Block{}
	for _, b := range blocks {
		file, ok := r.fileOf(b.File)
		if !ok {
			continue
		}
		blk := Block{File: file, StartLine: b.StartLine, EndLine: b.EndLine}
		r.seen[blk] = true
		if b.Count == 0 {
			continue
		}
		r.hit[blk] = true
		out = append(out, blk)
	}
	return out
}

func (r recorder) dead() []Block {
	var out []Block
	for b := range r.seen {
		if !r.hit[b] {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].StartLine < out[j].StartLine
	})
	return out
}

func (r recorder) fileOf(profileFile string) (string, bool) {
	rel, ok := r.dirs[path.Dir(profileFile)]
	if !ok {
		return "", false
	}
	return path.Join(rel, path.Base(profileFile)), true
}

func loadPackages(ctx context.Context, dir string, patterns []string) ([]golist.Package, error) {
	all, err := golist.Load(ctx, dir, patterns)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, p := range all {
		if p.Dir != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func overheadMS(ctx context.Context, dir, importPath string) (int64, error) {
	for i := 0; i < 2; i++ {
		start := time.Now()
		if _, err := run(ctx, dir, "go", "test", "-count=1", "-run", "^$", importPath); err != nil {
			return 0, fmt.Errorf("build tests of %s: %w: %w", importPath, errBuildTests, err)
		}
		if i == 1 {
			return time.Since(start).Milliseconds(), nil
		}
	}
	return 0, nil
}
