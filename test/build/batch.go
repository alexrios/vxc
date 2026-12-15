package build

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/test/recovery"
)

// Batch is what the native builds of one module share: go env's values and go list's view of their dependencies.
type Batch struct {
	env   map[string]string
	deps  map[string]listed
	dir   string
	cwd   string
	tests func() (map[string]listed, error)
	sched *schedBatch
	graph *Graph

	modules moduleMemo

	vx  *vxlintRun
	vet *Vet

	vetOnce sync.Once
	vetter  *vetter
	vetErr  error
}

// Resolve runs go env and, from dir, one go list -test -export -deps over pkgs, or, under coverage or fuzzing, go list
// -export -deps over the union of the roots with go list -test awaited when used.
func Resolve(ctx context.Context, dir string, env []string, in Instrument, pkgs []Package) (*Batch, error) {
	type envResult struct {
		vals map[string]string
		err  error
	}
	envc := make(chan envResult, 1)
	result := envResult{err: errors.New("go env panicked")}
	go func() {
		defer recovery.Done(ctx, func() { envc <- result })
		v, err := goEnv(ctx, dir, env, toolEnv...)
		result = envResult{v, err}
	}()
	e := sync.OnceValue(func() envResult { return <-envc })
	b := &Batch{dir: dir, cwd: in.Cwd, deps: map[string]listed{}, tests: func() (map[string]listed, error) { return nil, nil }}
	if in.Vet != nil && in.Vet.Engine == vxlintEngine && in.Vet.Vxlint != "" {
		paths := make([]string, len(pkgs))
		for i, p := range pkgs {
			paths[i] = p.ImportPath
		}
		b.vet = in.Vet
		b.vx = startVxlintWith(ctx, in.Vet.Vxlint, dir, env, paths, vxlintNames(*in.Vet, paths), vxlintFacts{Dir: in.Vet.Facts, Remote: in.Vet.Remote, Tags: in.FileTags(), LateExports: in.exportsReusable()})
		defer b.vx.provideExports(nil)
	}
	plain := in.Cover == nil && !in.Fuzz
	finish := func() (*Batch, error) {
		r := e()
		b.env = r.vals
		return b, r.err
	}
	var roots, tested []string
	for _, p := range pkgs {
		r, err := rootsOf(p, in)
		if err != nil {
			continue
		}
		roots, tested = append(roots, r...), append(tested, p.ImportPath)
	}
	if len(tested) == 0 {
		return finish()
	}
	if plain {
		flags, err := in.listFlags("", "", dir)
		if err != nil {
			return nil, err
		}
		all, err := list(ctx, dir, env, listFields(in), slices.Concat([]string{"-test", "-export", "-deps"}, flags, tested))
		if err != nil {
			return nil, err
		}
		exports := map[string]string{}
		for _, l := range all {
			b.deps[l.ImportPath] = l
			if l.Export != "" && l.Error == nil {
				exports[l.ImportPath] = l.Export
			}
		}
		b.vx.provideExports(exports)
		b.tests = func() (map[string]listed, error) { return b.deps, nil }
		done, err := finish()
		if err == nil {
			done.prefetchSums(ctx)
			done.prefetchVet(ctx, in, env, pkgs)
		}
		return done, err
	}
	vals := e()
	if vals.err != nil {
		return nil, vals.err
	}
	b.env = vals.vals
	flags, err := in.listFlags(vals.vals["GOOS"], vals.vals["GOARCH"], dir)
	if err != nil {
		return nil, err
	}
	b.tests = sync.OnceValues(func() (map[string]listed, error) {
		all, err := list(ctx, dir, env, listFields(in), slices.Concat([]string{"-test", in.tagFlag()}, tested))
		if err != nil {
			return nil, err
		}
		out := map[string]listed{}
		for _, l := range all {
			out[l.ImportPath] = l
		}
		return out, nil
	})
	deps, err := list(ctx, dir, env, listFields(in), slices.Concat([]string{"-export", "-deps"}, flags, slices.Compact(sorted(roots))))
	if err != nil {
		return nil, err
	}
	for _, d := range deps {
		b.deps[d.ImportPath] = d
	}
	return b, nil
}

func (b *Batch) export(name string, l listed) string {
	if l.Export != "" || b.sched == nil {
		return l.Export
	}
	return b.sched.export(name)
}

func (b *Batch) prefetchSums(ctx context.Context) {
	archives := make([]string, 0, len(b.deps))
	for _, l := range b.deps {
		if l.Export != "" {
			archives = append(archives, l.Export)
		}
	}
	recovery.Go(ctx, func() { prefetchExportSums(ctx, archives) })
}

func rootsOf(p Package, in Instrument) ([]string, error) {
	fset := token.NewFileSet()
	var roots []string
	name := ""
	for i, n := range slices.Concat(p.CgoFiles, p.GoFiles, p.TestGoFiles, p.XTestGoFiles) {
		f, err := parser.ParseFile(fset, join(p.Dir, n), nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if i == len(p.CgoFiles) {
			name = f.Name.Name
		}
		read := imports
		if i < len(p.CgoFiles) {
			read = cgoImports
		}
		paths, err := read([]*ast.File{f})
		if err != nil {
			return nil, err
		}
		roots = append(roots, paths...)
	}
	return testRoots(p.ImportPath, roots, in, ownArchive(p, in, name)), nil
}

func ownArchive(p Package, in Instrument, name string) bool {
	return len(p.TestGoFiles) == 0 && len(p.GoFiles) > 0 && name != "main" && in.Cover == nil && !in.Fuzz
}

func testRoots(pkg string, imported []string, in Instrument, own bool) []string {
	roots := slices.Concat(imported, []string{"os", "reflect", "testing", "testing/internal/testdeps"}, in.roots())
	if own {
		return slices.Compact(sorted(append(roots, pkg)))
	}
	return slices.DeleteFunc(slices.Compact(sorted(roots)), func(s string) bool { return s == pkg })
}

func (b *Batch) importcfg(pkg string, roots []string) (importcfg, bool, []string, error) {
	cfg := importcfg{}
	var rebuilt []string
	seen := map[string]bool{}
	own := slices.Contains(roots, pkg)
	recompiled := false
	if suffix := " [" + pkg + ".test]"; b.sched != nil && slices.ContainsFunc(b.deps[pkg+suffix].Deps, func(d string) bool { return strings.HasSuffix(d, suffix) }) {
		return nil, false, nil, unsupported("a test file of %s imports a package that imports %s", pkg, pkg)
	}
	for _, r := range roots {
		if seen[r] {
			continue
		}
		d, _, ok := b.entry(pkg, r)
		if !ok {
			return nil, false, nil, fmt.Errorf("%w: dependency %s was not listed", ErrUnsupported, r)
		}
		back := !own && depsContain(d.Deps, pkg)
		for _, name := range append([]string{r}, d.Deps...) {
			path, _, _ := strings.Cut(name, " [")
			if seen[path] || b.sched != nil && path == pkg && !own {
				continue
			}
			seen[path] = true
			variant, need, err := b.add(cfg, pkg, path, back)
			if err != nil {
				return nil, false, nil, err
			}
			recompiled = recompiled || variant
			if need {
				rebuilt = append(rebuilt, path)
			}
		}
	}
	return cfg, recompiled, rebuilt, nil
}

func (b *Batch) entry(pkg, path string) (d listed, variant, ok bool) {
	if path != pkg {
		if v, ok := b.deps[path+" ["+pkg+".test]"]; ok {
			return v, true, true
		}
	}
	d, ok = b.deps[path]
	return d, false, ok
}

var depsContain = slices.Contains[[]string, string]

func (b *Batch) add(cfg importcfg, pkg, path string, back bool) (variant, rebuild bool, err error) {
	d, variant, ok := b.entry(pkg, path)
	rebuild = back && !variant && path != pkg && depsContain(d.Deps, pkg)
	switch {
	case path == "unsafe":
		return false, false, nil
	case variant && b.sched != nil && d.Error == nil:
		return false, true, nil
	case ok && d.Error != nil && strings.HasPrefix(d.Error.Err, "# "+path+"\n"):
		return false, false, &CompileError{Package: path, Tool: "compile", Output: b.rebase(strings.TrimPrefix(d.Error.Err, "# "+path+"\n"))}
	case !ok || d.Error != nil || b.export(path, d) == "":
		return false, false, fmt.Errorf("%w: dependency %s did not build", ErrUnsupported, path)
	case strings.Contains(path, "/vendor/"):
		return false, false, fmt.Errorf("%w: vendored dependency %s", ErrUnsupported, path)
	}
	cfg[path] = b.export(path, d)
	return variant, rebuild, nil
}

var ownTestMain bool

func (b *Batch) goTestMain(pkg string, in Instrument) (string, importcfg, bool) {
	if ownTestMain || in.Cover != nil || in.Fuzz || b.tests == nil {
		return "", nil, false
	}
	all, err := b.tests()
	if err != nil {
		return "", nil, false
	}
	m, ok := all[pkg+".test"]
	if !ok || m.Error != nil || len(m.GoFiles) != 1 || !filepath.IsAbs(m.GoFiles[0]) {
		return "", nil, false
	}
	cfg := importcfg{}
	for _, name := range m.Deps {
		d, ok := all[name]
		switch {
		case name == "unsafe":
			continue
		case !ok || d.Error != nil || b.export(name, d) == "" || strings.Contains(name, "/vendor/"):
			return "", nil, false
		}
		if prev, dup := cfg[plain(name)]; dup && prev != b.export(name, d) {
			return "", nil, false
		}
		cfg[plain(name)] = b.export(name, d)
	}
	return m.GoFiles[0], cfg, true
}

func (b *Batch) godebug(pkg string) (string, error) {
	all, err := b.tests()
	return all[pkg+".test"].DefaultGODEBUG, err
}

func (b *Batch) prebuilt(pkg string, variant, xtest bool, in Instrument) (importcfg, bool) {
	if in.Cover != nil || in.Fuzz {
		return nil, false
	}
	all, err := b.tests()
	if err != nil {
		return nil, false
	}
	get := func(name string) (string, bool) {
		l, ok := all[name]
		e := b.export(name, l)
		return e, ok && l.Error == nil && e != ""
	}
	out := importcfg{}
	for _, w := range []struct {
		want     bool
		key, pkg string
	}{{variant, pkg + " [" + pkg + ".test]", pkg}, {xtest, pkg + "_test [" + pkg + ".test]", pkg + "_test"}} {
		if !w.want {
			continue
		}
		a, ok := get(w.key)
		if !ok {
			return nil, false
		}
		out[w.pkg] = a
	}
	return out, true
}

var positioned = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?m)^(\S+?\.(?:go|s|c|h)):(\d+)`) })

func (b *Batch) rebase(out string) string {
	if b.cwd == "" || b.dir == "" {
		return out
	}
	return positioned().ReplaceAllStringFunc(out, func(m string) string {
		sub := positioned().FindStringSubmatch(m)
		file := sub[1]
		if !filepath.IsAbs(file) {
			file = filepath.Join(b.dir, file)
		}
		rel := file
		if r, err := filepath.Rel(b.cwd, file); err == nil && len(r) < len(file) {
			rel = r
		}
		if !strings.HasPrefix(rel, ".") && !strings.Contains(sub[1], "/") {
			rel = "./" + rel
		}
		return rel + ":" + sub[2]
	})
}
