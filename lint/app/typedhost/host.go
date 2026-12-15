// Package typedhost links the typed engine into a binary: it runs a typed request in this process or serves requests on a
// daemon socket, so the syntax-only vxlint that does not import it links none of the engine.
package typedhost

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/dirwatch"
	"github.com/versatile-sh/vxc/kit/memory"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic/settings"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec"
	"github.com/versatile-sh/vxc/lint/typed/native/spancheck"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Host runs the typed engine of this binary; the zero value is ready to use.
type Host struct{}

const (
	typedMinPercent = 100
	typedMaxPercent = 100
)

var _ typedapi.Host = Host{}

type tuning struct {
	levers    typed.Levers
	listCache bool
	budget    int64
}

var leverSwitches = map[string]func(*tuning){
	"signature-deps": func(t *tuning) { t.levers.SignatureOnlyDeps = false },
	"cutoff":         func(t *tuning) { t.levers.Cutoff = false },
	"prefilter":      func(t *tuning) { t.levers.Prefilter = false },
	"critical-path":  func(t *tuning) { t.levers.CriticalPath = false },
	"printf-scan":    func(t *tuning) { t.levers.PrintfScan = false },
	"scoped-facts":   func(t *tuning) { t.levers.ScopedFacts = false },
	"shared-imports": func(t *tuning) { t.levers.SharedImports = false },
	"export-data":    func(t *tuning) { t.levers.ExportData = false },
	"vendor-deps":    func(t *tuning) { t.levers.VendorDeps = false },
	"list-cache":     func(t *tuning) { t.listCache = false },
	"memory-budget":  func(t *tuning) { t.budget = 0 },
}

var loaders = map[string]func(r typedapi.Request, cacheDir string) typed.Lister{
	"kit": func(r typedapi.Request, cacheDir string) typed.Lister {
		return typed.KitLoad{Tags: r.Tags, Environ: environOr(r.Environ), CacheDir: cacheDir}
	},
	"go-list": func(r typedapi.Request, _ string) typed.Lister { return typed.GoList{Tags: r.Tags, Environ: r.Environ} },
}

func known[V any](m map[string]V) string { return strings.Join(slices.Sorted(maps.Keys(m)), ", ") }

func tune(off []string) (tuning, error) {
	t := tuning{levers: typed.AllLevers(), listCache: true, budget: typed.BudgetFor(debug.SetMemoryLimit(-1))}
	for _, name := range off {
		sw, ok := leverSwitches[name]
		if !ok {
			return t, fmt.Errorf("unknown lever %q; known levers: %s", name, known(leverSwitches))
		}
		sw(&t)
	}
	return t, nil
}

type state struct {
	mem      *cache.Memory
	universe *typed.Universe
	list     *sessionListCache
	watch    *daemonWatchCache
}

// Run runs one typed request in this process.
func (Host) Run(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
	return run(ctx, r, state{})
}

// NewSession returns a runner that shares an in-memory cache and Universe across calls.
func (Host) NewSession() func(context.Context, typedapi.Request) (typedapi.Outcome, error) {
	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse(), list: &sessionListCache{}}
	return func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		return run(ctx, r, st)
	}
}

var runMu sync.Mutex

func run(ctx context.Context, r typedapi.Request, st state) (typedapi.Outcome, error) {
	runMu.Lock()
	defer runMu.Unlock()
	t, err := tune(r.Off)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	newLister, ok := loaders[r.Loader]
	if !ok {
		return typedapi.Outcome{}, fmt.Errorf("unknown loader %q; known loaders: %s", r.Loader, known(loaders))
	}
	as, err := typed.Select(r.Names)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	if r.Golangci {
		for i := range as {
			switch as[i].Name {
			case "gocritic":
				as[i].Configure = gocritic.ConfigureQuiet
			case "spancheck":
				as[i].Configure = spancheck.ConfigureGolangci
			}
		}
	}
	as, err = typed.ConfigureAt(as, r.Settings, r.Cwd)
	if err != nil {
		if te, ok := errors.AsType[*typedapi.TestifylintError](err); ok && r.Golangci {
			return typedapi.Outcome{}, runnerFailure("testifylint: " + te.Error())
		}
		if se, ok := errors.AsType[*settings.SettingsError](err); ok && r.Golangci {
			return typedapi.Outcome{}, &typedapi.ExitError{Code: 3, Err: fmt.Errorf("level=error msg=%q", "[linters_context] gocritic: invalid settings: "+se.Golangci)}
		}
		return typedapi.Outcome{}, err
	}
	sc, err := typed.StaticcheckFor(r.Settings)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	salt, err := json.Marshal(r.Settings)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	if slices.ContainsFunc(as, func(a typed.Analyzer) bool { return a.ConfigureAt != nil }) {
		salt = append(salt, r.Cwd...)
	}
	if slices.ContainsFunc(as, func(a typed.Analyzer) bool { return a.Name == "gosec" }) {
		if key := gosec.UseEnviron(environOr(r.Environ)); key != "" {
			salt = append(salt, "\x00"+key...)
		}
	}
	var store, deps cache.Store
	var remote cache.Tolerant
	var index *cache.Files
	loadDir := ""
	cacheRoot := ""
	if !r.NoCache {
		var err error
		cacheRoot, err = typedapi.CacheRoot(r.CacheDir)
		if err != nil {
			return typedapi.Outcome{}, err
		}
	}
	watchEligible := isWatchEligible(r, st)
	var fp [32]byte
	var armed *dirwatch.Watcher
	if watchEligible {
		fp = requestFingerprint(r, cacheRoot, salt)
		if cached, ok := st.watch.lookup(r.Root, fp); ok {
			return cached, nil
		}
		armed = st.watch.armBeforeRun(r.Root, requestExtraWatchDirs(r))
	}
	if !r.NoCache {
		if r.Remote != "" {
			rs, err := remoteStore(r.Remote, r.Environ)
			if err != nil {
				return typedapi.Outcome{}, err
			}
			if r.RemoteReadOnly {
				rs = cache.ReadOnly{Store: rs}
			}
			remote = cache.NewTolerant(rs)
		}
		tier := func(dir string) cache.Store {
			var s cache.Store = cache.Dir(filepath.Join(cacheRoot, dir))
			if remote.Store != nil {
				s = cache.Layered{Fast: s, Slow: remote}
			}
			if st.mem != nil {
				s = cache.Layered{Fast: st.mem, Slow: s}
			}
			return s
		}
		store, deps, loadDir = tier(typedapi.ProjectTier), tier(typedapi.DepsTier), filepath.Join(cacheRoot, "load")
		index, _ = cache.Open(filepath.Join(cacheRoot, "lint"), time.Now)
	}
	lister := newLister(r, loadDir)
	var loader typed.Loader = lister
	if store != nil && t.listCache {
		loader = typed.CachedList{List: lister, Store: store, Index: index}
	}
	if st.list != nil {
		loader = &sessionLoader{
			cache:   st.list,
			inner:   loader,
			lister:  lister,
			loader:  r.Loader,
			tags:    r.Tags,
			environ: environOr(r.Environ),
		}
	}
	var observer *watchLoadObserver
	if armed != nil {
		observer = &watchLoadObserver{
			inner:     loader,
			lister:    lister,
			watch:     st.watch,
			armed:     armed,
			canonRoot: canonicalDir(r.Root),
		}
		loader = observer
	}
	defer memory.Tune(typedMinPercent, typedMaxPercent)()
	res, err := typed.Run(ctx, typed.Options{Dir: r.Root, Cwd: r.Cwd, Patterns: patternsOr(r.Patterns), Analyzers: as, Loader: loader, Store: store, DepStore: deps, Workers: r.Workers, Version: version(r.NoCache, index), Levers: t.levers, Budget: t.budget, Universe: st.universe, Settings: string(salt), Staticcheck: sc, Exports: exportsOf(r), NoTests: r.NoTests, SkipOnIllTyped: r.SkipOnIllTyped, Timed: r.Timed, CollectFixes: r.CollectFixes})
	if err != nil {
		return typedapi.Outcome{}, err
	}
	s := res.Stats
	out := typedapi.Outcome{Findings: res.Findings, Fixes: res.Fixes, PkgNames: res.PkgNames, FileHashes: res.FileHashes, Stats: typedapi.Stats{Packages: s.Packages, Roots: s.Roots, Checked: s.Checked, Hits: s.Hits, Prefilter: s.Prefilter, DepErrors: s.DepErrors, Facts: s.Facts, Skipped: s.Skipped, Exported: s.Exported}, Uncompiled: res.Uncompiled, Broken: res.Broken, BrokenDirs: res.BrokenDirs, Cut: res.Cut}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, e.Error())
		if ce, ok := errors.AsType[*gocritic.CheckerError](e); ok && r.Golangci {
			return typedapi.Outcome{}, runnerFailure("gocritic: " + ce.Err.Error())
		}
		if _, ok := errors.AsType[*typed.AnalyzerError](e); ok {
			out.AnalyzerErrors = append(out.AnalyzerErrors, e.Error())
			if out.Panic == nil {
				out.Panic, _ = errors.AsType[*typedapi.AnalyzerPanicError](e)
			}
		}
	}
	if res.CacheErr != nil {
		out.CacheErr = res.CacheErr.Error()
	}
	if remote.Store != nil && remote.Err() != nil {
		out.RemoteErr = remote.Err().Error()
	}
	if watchEligible && armed != nil && isCacheableOutcome(out) {
		if observer != nil && len(observer.missingDirs) > 0 {
			st.watch.addExtraDirs(r.Root, observer.missingDirs)
		} else {
			st.watch.store(r.Root, armed, fp, out)
		}
	}
	return out, nil
}

func runnerFailure(detail string) error {
	return &typedapi.ExitError{Code: 3, Err: fmt.Errorf("level=warning msg=%q\nlevel=error msg=%q",
		"[runner] Can't run linter goanalysis_metalinter: "+detail,
		"Running error: can't run linter goanalysis_metalinter\n"+detail)}
}

func patternsOr(p []string) []string {
	if len(p) == 0 {
		return []string{"./..."}
	}
	return p
}

func environOr(environ []string) []string {
	if environ == nil {
		return os.Environ()
	}
	return environ
}

func remoteStore(spec string, environ []string) (cache.Store, error) {
	return cache.OpenRemote(spec, environOr(environ), cache.Context{Context: context.Background, Clock: time.Now})
}

// Serve answers typed requests on the unix socket sock, keeping the typed cache in memory, until idle passes without one
// or a request asks it to stop.
func (Host) Serve(sock string, idle time.Duration) error {
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return err
	}
	if c, err := new(net.Dialer).DialContext(context.Background(), "unix", sock); err == nil {
		_ = c.Close()
		return fmt.Errorf("a daemon already listens on %s", sock)
	}
	_ = os.Remove(sock)
	ln, err := new(net.ListenConfig).Listen(context.Background(), "unix", sock)
	if err != nil {
		return err
	}
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	mine, _ := os.Stat(sock)
	defer removeIfOurs(sock, mine)
	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse(), watch: newDaemonWatchCache()}
	defer st.watch.close()
	timer := time.AfterFunc(idle, func() { _ = ln.Close() })
	for {
		conn, err := ln.Accept()
		if err != nil {
			return nil
		}
		timer.Stop()
		if answer(conn, st) {
			return nil
		}
		timer.Reset(idle)
	}
}

func removeIfOurs(sock string, mine os.FileInfo) {
	if mine == nil {
		return
	}
	if now, err := os.Stat(sock); err == nil && os.SameFile(mine, now) {
		_ = os.Remove(sock)
	}
}

var requestTimeout = 5 * time.Second

func answer(conn net.Conn, st state) (stop bool) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(requestTimeout))
	stop, _ = typedapi.RespondContext(context.Background(), conn, conn, func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		return run(ctx, r, st)
	})
	return stop
}

func version(noCache bool, index *cache.Files) string {
	if noCache {
		return "no-cache"
	}
	return typedapi.BuildVersionWith(func() string {
		if index == nil {
			return ""
		}
		sum, err := cache.ExecutableSum(index)
		if err != nil {
			return ""
		}
		return fmt.Sprintf("exe-%x", sum)
	})
}

func exportsOf(r typedapi.Request) func() typed.ExportFiles {
	switch {
	case len(r.Exports) > 0:
		return func() typed.ExportFiles { return r.Exports }
	case r.LateExports != nil:
		return func() typed.ExportFiles { return r.LateExports() }
	}
	return nil
}

type sessionListCache struct {
	root     string
	loader   string
	tags     []string
	environ  []string
	patterns []string
	env      typed.Env
	pkgs     []*typed.Package
	loads    int
	reuses   int
}

type sessionLoader struct {
	cache   *sessionListCache
	inner   typed.Loader
	lister  typed.Lister
	loader  string
	tags    []string
	environ []string
}

func (s *sessionLoader) Load(ctx context.Context, dir string, patterns []string) (typed.Env, []*typed.Package, error) {
	if env, pkgs, ok := s.cache.reuse(dir, patterns, s.loader, s.tags, s.environ); ok {
		s.cache.reuses++
		return env, pkgs, nil
	}
	s.cache.loads++
	env, pkgs, err := s.inner.Load(ctx, dir, patterns)
	if err != nil {
		return env, pkgs, err
	}
	if len(pkgs) > 0 && !slices.ContainsFunc(pkgs, func(p *typed.Package) bool { return p.Error != nil }) {
		if len(s.cache.pkgs) == 0 || !isScopedDirPatterns(patterns) {
			s.cache.record(dir, patterns, s.loader, s.tags, s.environ, env, pkgs)
		}
	}
	return env, pkgs, nil
}

func (s *sessionLoader) Compile(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	if cc, ok := any(s.lister).(typed.Compiler); ok {
		return cc.Compile(ctx, dir, paths)
	}
	return nil, errors.New("the loader cannot run the cgo preprocessor")
}

func (s *sessionLoader) CompileWithoutTests(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	if cc, ok := any(s.lister).(interface {
		CompileWithoutTests(context.Context, string, []string) (map[string][]string, error)
	}); ok {
		return cc.CompileWithoutTests(ctx, dir, paths)
	}
	return s.Compile(ctx, dir, paths)
}

func (s *sessionLoader) ExportImports(ctx context.Context, dir string, paths []string) error {
	if ie, ok := any(s.lister).(interface {
		ExportImports(context.Context, string, []string) error
	}); ok {
		return ie.ExportImports(ctx, dir, paths)
	}
	return errors.New("the loader cannot export imports")
}

func (s *sessionLoader) CompileStandard(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error) {
	if sc, ok := any(s.lister).(interface {
		CompileStandard(context.Context, string, []string, bool) (map[string][]string, error)
	}); ok {
		return sc.CompileStandard(ctx, dir, paths, tests)
	}
	return s.Compile(ctx, dir, paths)
}

func (c *sessionListCache) record(dir string, patterns []string, loaderName string, tags, environ []string, env typed.Env, pkgs []*typed.Package) {
	c.root = canonicalDir(dir)
	c.loader = loaderName
	c.tags = slices.Clone(tags)
	c.environ = slices.Clone(environ)
	c.patterns = slices.Clone(patterns)
	c.env = env
	c.env.Tags = slices.Clone(env.Tags)
	c.pkgs = make([]*typed.Package, len(pkgs))
	for i, p := range pkgs {
		c.pkgs[i] = clonePackage(p)
	}
}

type parsedGoFile struct {
	sum        cache.Key
	pkgName    string
	rawImports []string
}

func (c *sessionListCache) reuse(dir string, patterns []string, loaderName string, tags, environ []string) (typed.Env, []*typed.Package, bool) {
	if len(c.pkgs) == 0 || c.root != canonicalDir(dir) || c.loader != loaderName || !slices.Equal(c.tags, tags) || !slices.Equal(c.environ, environ) {
		return typed.Env{}, nil, false
	}
	targetDirs, ok := scopedDirTargets(dir, patterns)
	if !ok {
		return typed.Env{}, nil, false
	}
	byID := make(map[string]*typed.Package, len(c.pkgs))
	targetPkgs := make(map[string][]*typed.Package, len(targetDirs))
	for _, p := range c.pkgs {
		byID[p.ID] = p
		cd := canonicalDir(p.Dir)
		if targetDirs[cd] && !p.DepOnly {
			targetPkgs[cd] = append(targetPkgs[cd], p)
		}
	}
	fset := token.NewFileSet()
	parsed := make(map[string]parsedGoFile)
	recomputedSums := make(map[string][]cache.Key)
	for cd := range targetDirs {
		pkgsInDir := targetPkgs[cd]
		if len(pkgsInDir) == 0 {
			return typed.Env{}, nil, false
		}
		knownGo := make(map[string]bool)
		for _, p := range pkgsInDir {
			if isSyntheticTestMain(p) {
				continue
			}
			if len(p.CgoFiles) > 0 {
				return typed.Env{}, nil, false
			}
			for _, list := range [][]string{p.GoFiles, p.TestGoFiles, p.XTestGoFiles} {
				for _, f := range list {
					knownGo[f] = true
				}
			}
		}
		diskGo, ok := dirGoNames(cd)
		if !ok || len(diskGo) != len(knownGo) {
			return typed.Env{}, nil, false
		}
		for _, name := range diskGo {
			if !knownGo[name] {
				return typed.Env{}, nil, false
			}
		}
		for _, p := range pkgsInDir {
			if isSyntheticTestMain(p) {
				continue
			}
			sums := make([]cache.Key, len(p.GoFiles))
			var gotImports []string
			for i, name := range p.GoFiles {
				fullPath := filepath.Join(p.Dir, name)
				info, seen := parsed[fullPath]
				if !seen {
					var parsedOK bool
					info, parsedOK = readAndParseImports(fset, fullPath)
					if !parsedOK {
						return typed.Env{}, nil, false
					}
					parsed[fullPath] = info
				}
				if info.pkgName != p.Name {
					return typed.Env{}, nil, false
				}
				sums[i] = info.sum
				for _, raw := range info.rawImports {
					resolved := raw
					if mapped, ok := p.ImportMap[raw]; ok {
						resolved = mapped
					}
					gotImports = append(gotImports, resolved)
				}
			}
			slices.Sort(gotImports)
			gotImports = slices.Compact(gotImports)
			wantImports := slices.Clone(p.Imports)
			slices.Sort(wantImports)
			wantImports = slices.Compact(wantImports)
			if !slices.Equal(gotImports, wantImports) {
				return typed.Env{}, nil, false
			}
			recomputedSums[p.ID] = sums
		}
	}
	reachable := make(map[string]bool, len(c.pkgs))
	queue := make([]*typed.Package, 0, len(targetDirs)*4)
	for _, p := range c.pkgs {
		if targetDirs[canonicalDir(p.Dir)] && !p.DepOnly {
			if !reachable[p.ID] {
				reachable[p.ID] = true
				queue = append(queue, p)
			}
		}
	}
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		for _, id := range p.Imports {
			if dep := byID[id]; dep != nil && !reachable[dep.ID] {
				reachable[dep.ID] = true
				queue = append(queue, dep)
			}
		}
		if len(p.CgoFiles) > 0 {
			for _, id := range []string{"runtime/cgo", "syscall"} {
				if dep := byID[id]; dep != nil && !reachable[dep.ID] {
					reachable[dep.ID] = true
					queue = append(queue, dep)
				}
			}
		}
	}
	out := make([]*typed.Package, 0, len(reachable))
	for _, p := range c.pkgs {
		if !reachable[p.ID] {
			continue
		}
		q := clonePackage(p)
		if targetDirs[canonicalDir(p.Dir)] && !p.DepOnly {
			q.DepOnly = false
			if sums, ok := recomputedSums[p.ID]; ok {
				q.Sums = sums
			}
		} else {
			q.DepOnly = true
		}
		out = append(out, q)
	}
	env := c.env
	env.Tags = slices.Clone(c.env.Tags)
	return env, out, true
}

func isScopedDirPatterns(patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, pat := range patterns {
		if pat == "." {
			continue
		}
		if !strings.HasPrefix(pat, "./") || strings.Contains(pat, "...") {
			return false
		}
	}
	return true
}

func scopedDirTargets(root string, patterns []string) (map[string]bool, bool) {
	if !isScopedDirPatterns(patterns) {
		return nil, false
	}
	out := make(map[string]bool, len(patterns))
	for _, pat := range patterns {
		full := filepath.Clean(filepath.Join(root, filepath.FromSlash(pat)))
		out[canonicalDir(full)] = true
	}
	return out, true
}

func canonicalDir(d string) string {
	if d == "" {
		return ""
	}
	c := filepath.Clean(d)
	if abs, err := filepath.Abs(c); err == nil {
		c = abs
	}
	if resolved, err := filepath.EvalSymlinks(c); err == nil {
		return resolved
	}
	return c
}

func isSyntheticTestMain(p *typed.Package) bool {
	return p.Name == "main" && strings.HasSuffix(p.ID, ".test")
}

func dirGoNames(dir string) ([]string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	var out []string
	for _, d := range entries {
		if d.IsDir() {
			continue
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.IsDir() {
				continue
			}
		}
		out = append(out, name)
	}
	return out, true
}

func readAndParseImports(fset *token.FileSet, fullPath string) (parsedGoFile, bool) {
	src, err := os.ReadFile(filepath.Clean(fullPath))
	if err != nil {
		return parsedGoFile{}, false
	}
	af, err := parser.ParseFile(fset, fullPath, src, parser.ImportsOnly)
	if err != nil || af == nil || af.Name == nil {
		return parsedGoFile{}, false
	}
	rawImports := make([]string, 0, len(af.Imports))
	for _, imp := range af.Imports {
		raw, err := strconv.Unquote(imp.Path.Value)
		if err != nil || raw == "C" || raw == "embed" {
			return parsedGoFile{}, false
		}
		rawImports = append(rawImports, raw)
	}
	return parsedGoFile{
		sum:        cache.Key(sha256.Sum256(src)),
		pkgName:    af.Name.Name,
		rawImports: rawImports,
	}, true
}

func clonePackage(p *typed.Package) *typed.Package {
	q := *p
	q.GoFiles = slices.Clone(p.GoFiles)
	q.CgoFiles = slices.Clone(p.CgoFiles)
	q.SFiles = slices.Clone(p.SFiles)
	q.SysoFiles = slices.Clone(p.SysoFiles)
	q.TestGoFiles = slices.Clone(p.TestGoFiles)
	q.XTestGoFiles = slices.Clone(p.XTestGoFiles)
	q.Imports = slices.Clone(p.Imports)
	q.ImportMap = maps.Clone(p.ImportMap)
	q.Sums = slices.Clone(p.Sums)
	q.Compiled = nil
	return &q
}
