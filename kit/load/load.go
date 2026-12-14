// Package load lists the packages that patterns name and all they import, as go list -e -deps [-test] does, without the go
// command: modules from go.mod, go.work, vendor/modules.txt and the module cache, files from a scanner that defers to go/build.
package load

import (
	"errors"
	"fmt"
	"go/build"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/safe"
)

// Config is everything a load reads from outside the files; CacheDir holds one index file, trusted for GOROOT and the
// module cache and validated by each file's name, mtime and size elsewhere, as go's module index.
type Config struct {
	Dir        string
	GOROOT     string
	GOMODCACHE string
	GOOS       string
	GOARCH     string
	GoVersion  string
	Tags       []string
	CgoEnabled bool
	GOWORK     string
	Mod        string
	Tests      bool
	Workers    int
	CacheDir   string
}

// Module is the module that provides a package: a main module, a module cache entry or a vendored module.
type Module struct {
	Path      string
	Version   string
	Dir       string
	GoVersion string
	Main      bool
	Replace   *Module
}

// Package is one package as go list -json reports it; Imported adds the implicit cgo and main dependencies to Imports.
// A test variant has ForTest set and an ImportPath such as "p [p.test]", "p_test [p.test]" or "p.test".
type Package struct {
	ImportPath     string
	Name           string
	Dir            string
	ForTest        string
	Standard       bool
	DepOnly        bool
	Cgo            bool
	GoFiles        []string
	CgoFiles       []string
	SFiles         []string
	SysoFiles      []string
	TestGoFiles    []string
	XTestGoFiles   []string
	EmbedFiles     []string
	TestEmbedFiles []string
	XTestEmbeds    []string
	Imports        []string
	ImportMap      map[string]string
	TestImports    []string
	XTestImports   []string
	Imported       []*Package
	Module         *Module
	Err            error

	root        bool
	noGo        bool
	testDirect  []*Package
	xtestDirect []*Package
	done        chan struct{}
}

// Result is a finished load: Packages in dependency order, each after everything it imports, and Roots,
// the packages the patterns matched followed by their test variants.
type Result struct {
	Packages []*Package
	Roots    []*Package
}

// FromGoEnv builds a Config for dir from the output of go env -json run in dir: GOROOT, GOMODCACHE, GOOS,
// GOARCH, GOVERSION, CGO_ENABLED, GOWORK and the -tags and -mod flags of GOFLAGS.
func FromGoEnv(env map[string]string, dir string) Config {
	c := Config{
		Dir: dir, GOROOT: env["GOROOT"], GOMODCACHE: env["GOMODCACHE"], GOOS: env["GOOS"], GOARCH: env["GOARCH"],
		GoVersion: env["GOVERSION"], CgoEnabled: env["CGO_ENABLED"] == "1", GOWORK: env["GOWORK"],
	}
	if c.GOWORK == "" {
		c.GOWORK = "off"
	}
	for _, f := range splitQuoted(env["GOFLAGS"]) {
		f = "-" + strings.TrimLeft(f, "-")
		if v, ok := strings.CutPrefix(f, "-tags="); ok {
			c.Tags = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
		}
		if v, ok := strings.CutPrefix(f, "-mod="); ok {
			c.Mod = v
		}
	}
	return c
}

// Load returns the packages that patterns (directories, import paths, or main-module paths ending in "/...") match
// and their dependencies; an unreadable go.mod or go.work is an error, a package that fails carries it in Err.
func Load(cfg Config, patterns ...string) (*Result, error) {
	if cfg.GOROOT == "" || cfg.GOOS == "" || cfg.GOARCH == "" {
		return nil, errors.New("load: GOROOT, GOOS and GOARCH must be set")
	}
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, err
	}
	cfg.Dir = dir
	if cfg.Workers <= 0 {
		cfg.Workers = runtime.GOMAXPROCS(0)
	}
	mods, err := openModules(cfg)
	if err != nil {
		return nil, err
	}
	ctx := buildContext(cfg)
	l := &loader{cfg: cfg, ctx: ctx, fast: newMatcher(ctx), mods: mods, pkgs: map[string]*Package{}, roots: map[string]bool{}, sem: make(chan struct{}, cfg.Workers), idx: openIndex(cfg.CacheDir)}
	roots, err := l.match(patterns)
	if err != nil {
		return nil, err
	}
	if cfg.Tests {
		for _, dep := range testMainDeps {
			l.packageFor(dep, filepath.Join(cfg.GOROOT, "src", dep), nil, true)
		}
	}
	l.wg.Wait()
	l.guard.Rethrow()
	l.idx.flush()
	roots = slices.DeleteFunc(roots, func(p *Package) bool { return p.noGo && p.root && l.wild[p.ImportPath] })
	collisions(l.pkgs)
	programs(l.pkgs)
	cycles(roots)
	all := roots
	if cfg.Tests {
		all = l.tests(roots)
	}
	pkgs := order(all)
	cmdline := map[*Package]bool{}
	for _, p := range all {
		cmdline[p] = true
	}
	for _, p := range pkgs {
		p.DepOnly = !cmdline[p]
	}
	return &Result{Packages: pkgs, Roots: all}, nil
}

type loader struct {
	cfg      Config
	ctx      build.Context
	fast     *matcher
	mods     *modules
	mu       sync.Mutex
	pkgs     map[string]*Package
	roots    map[string]bool
	wild     map[string]bool
	res      sync.Map
	listings sync.Map
	gomods   sync.Map
	idx      *index
	guard    safe.Guard
	wg       sync.WaitGroup
	sem      chan struct{}
}

func buildContext(cfg Config) build.Context {
	ctx := build.Default
	ctx.GOROOT, ctx.GOPATH, ctx.GOOS, ctx.GOARCH = cfg.GOROOT, "", cfg.GOOS, cfg.GOARCH
	ctx.CgoEnabled, ctx.BuildTags, ctx.Dir = cfg.CgoEnabled, cfg.Tags, ""
	ctx.HasSubdir = func(root, dir string) (string, bool) {
		rel, ok := strings.CutPrefix(dir, root+string(filepath.Separator))
		return filepath.ToSlash(rel), ok
	}
	if minor, ok := goMinor(cfg.GoVersion); ok {
		ctx.ReleaseTags = nil
		for i := 1; i <= minor; i++ {
			ctx.ReleaseTags = append(ctx.ReleaseTags, "go1."+strconv.Itoa(i))
		}
	}
	if cfg.GOARCH != runtime.GOARCH {
		ctx.ToolTags = slices.DeleteFunc(slices.Clone(ctx.ToolTags), func(t string) bool { return !strings.HasPrefix(t, "goexperiment.") })
		ctx.ToolTags = append(ctx.ToolTags, archLevel[cfg.GOARCH]...)
	}
	return ctx
}

var archLevel = map[string][]string{
	"amd64": {"amd64.v1"}, "arm64": {"arm64.v8.0"}, "arm": {"arm.5"}, "386": {"386.sse2"},
	"mips": {"mips.hardfloat"}, "mipsle": {"mipsle.hardfloat"}, "mips64": {"mips64.hardfloat"}, "mips64le": {"mips64le.hardfloat"},
	"ppc64": {"ppc64.power8"}, "ppc64le": {"ppc64le.power8"}, "riscv64": {"riscv64.rva20u64"}, "wasm": {},
}

func goMinor(v string) (int, bool) {
	v, ok := strings.CutPrefix(v, "go1.")
	if !ok {
		return 0, false
	}
	if i := strings.IndexAny(v, ".-+ rcbeta"); i >= 0 {
		v = v[:i]
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

func (l *loader) packageFor(path, dir string, mod *Module, std bool) *Package {
	l.mu.Lock()
	p, ok := l.pkgs[path]
	if !ok {
		p = &Package{ImportPath: path, Dir: dir, Module: mod, Standard: std, root: l.roots[path], done: make(chan struct{})}
		l.pkgs[path] = p
	}
	l.mu.Unlock()
	if !ok {
		l.wg.Add(1)
		go func() {
			defer l.guard.Done(l.wg.Done)
			closed := false
			defer func() {
				if !closed {
					close(p.done)
				}
			}()
			info := l.readLimited(p)
			p.noGo = info.noGo
			l.resolveAll(p, info)
			closed = true
			close(p.done)
		}()
	}
	return p
}

func (l *loader) readLimited(p *Package) *sourceInfo {
	l.sem <- struct{}{}
	defer func() { <-l.sem }()
	return l.read(p)
}

func failed(path string, err error) *Package {
	p := &Package{ImportPath: path, Err: err, done: make(chan struct{})}
	close(p.done)
	return p
}

func (p *Package) setErr(err error) {
	if p.Err == nil {
		p.Err = err
	}
}

// String returns the import path.
func (p *Package) String() string { return p.ImportPath }

func errorf(format string, args ...any) error { return fmt.Errorf(format, args...) }

func splitQuoted(s string) []string {
	var out []string
	for {
		s = strings.TrimLeft(s, " \t\n\r")
		if s == "" {
			return out
		}
		if q := s[0]; q == '\'' || q == '"' {
			end := strings.IndexByte(s[1:], q)
			if end < 0 {
				return append(out, s[1:])
			}
			out = append(out, s[1:1+end])
			s = s[2+end:]
			continue
		}
		end := strings.IndexAny(s, " \t\n\r")
		if end < 0 {
			return append(out, s)
		}
		out = append(out, s[:end])
		s = s[end:]
	}
}
