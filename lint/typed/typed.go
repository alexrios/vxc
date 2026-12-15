// Package typed is the Tier T engine: go/analysis analyzers over packages type-checked one at a time against the export
// data of their dependencies, with every result kept in a content-addressed cache.
package typed

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/versatile-sh/vxc/tools/staticcheck/config"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rule"
)

const contextcheckName = "contextcheck"

// Levers turns each optimisation on; vxlint enables all of them, the benchmarks switch one off at a time.
type Levers struct {
	SignatureOnlyDeps bool
	Cutoff            bool
	Prefilter         bool
	CriticalPath      bool
	ScopedFacts       bool
	SharedImports     bool
	VendorDeps        bool
	PrintfScan        bool
	ExportData        bool
}

// DefaultBudget is the smallest source size of packages checked at once, the cap on a machine with little memory.
const DefaultBudget = 4 << 20

// BudgetFor returns the source size of packages checked at once under a soft memory limit: a 1024th of it, at least DefaultBudget.
func BudgetFor(limit int64) int64 { return max(DefaultBudget, limit>>10) }

// AllLevers returns the default engine optimisations.
func AllLevers() Levers {
	return Levers{SignatureOnlyDeps: true, Cutoff: true, Prefilter: true, CriticalPath: true, ScopedFacts: true, SharedImports: true, VendorDeps: true, PrintfScan: true, ExportData: true}
}

// Options configures one run: Cwd is where the go command resolves a relative -overlay (the process's directory when empty), a nil Store runs without a cache, DepStore keeps GOROOT and module packages apart, Version and Settings salt every key.
// SkipOnIllTyped stops analysing once a root fails to type-check; Budget caps the source checked at once (0: none); Exports, when set, returns the go command's export data files once known (nil before), which unchanged dependencies load from.
type Options struct {
	Dir            string
	Cwd            string
	Patterns       []string
	Analyzers      []Analyzer
	Loader         Loader
	Store          cache.Store
	DepStore       cache.Store
	Workers        int
	Version        string
	Levers         Levers
	Budget         int64
	Universe       *Universe
	Settings       string
	Staticcheck    *config.Config
	Exports        func() ExportFiles
	NoTests        bool
	SkipOnIllTyped bool
	Timed          bool
	CollectFixes   bool

	rootSalt string
	overlay  map[string]string
}

// Stats counts what a run did: packages, roots, type-checks, cache hits and pre-filter reductions.
// Facts counts the packages type-checked with bodies for facts, Skipped those the printf pre-scan left at a signature check, Exported those loaded from the go command's export data instead of checked.
type Stats struct {
	Packages  int
	Roots     int
	Checked   int
	Hits      int
	Prefilter int
	DepErrors int
	Facts     int
	Skipped   int
	Exported  int
}

// Result is the outcome of a run: findings sorted and deduplicated, errors that make the verdict unusable, and stats.
// Uncompiled marks a dependency checked without its cgo files, Broken the packages that failed to check and BrokenDirs their directories, Cut a stop after an ill-typed root.
type Result struct {
	Findings   []port.Finding
	Fixes      []port.FindingFix
	PkgNames   map[string]map[string]string
	FileHashes map[string][32]byte
	Checked    []string
	Broken     []string
	BrokenDirs []string
	Errors     []error
	CacheErr   error
	Stats      Stats
	Uncompiled bool
	Cut        bool
}

// Run loads the packages of opts.Patterns, checks each along the import graph and returns the findings of the roots.
func Run(ctx context.Context, opts Options) (Result, error) {
	if len(opts.Analyzers) == 0 {
		return Result{}, errors.New("no typed analyzer selected")
	}
	if opts.Staticcheck != nil {
		opts.Settings += fmt.Sprintf(";staticcheck:%+v", *opts.Staticcheck)
	}
	end := listSpan.Start()
	env, pkgs, err := opts.Loader.Load(ctx, opts.Dir, opts.Patterns)
	end()
	if err != nil {
		return Result{}, loadFailure(err)
	}
	if opts.NoTests {
		pkgs = withoutTests(pkgs)
	}
	if opts.overlay = readOverlay(env.GoFlags, workdirOr(opts.Cwd)); opts.overlay != nil {
		for _, p := range pkgs {
			p.Sums = nil
		}
	}
	opts.rootSalt = goModSalt(pkgs, opts.Analyzers)
	memo, memoOK := cache.Key{}, false
	if opts.Store != nil {
		memo, memoOK = runMemoKey(env, pkgs, opts)
		if memoOK {
			if r, ok := loadMemo(opts.Store, memo, opts.CollectFixes); ok {
				return r, nil
			}
		}
	}
	res, hasFixes, err := runGraph(ctx, env, pkgs, opts, memoOK)
	if memoOK && err == nil && len(res.Errors) == 0 && res.CacheErr == nil && !res.Uncompiled && !res.Cut && len(res.Broken) == 0 {
		if err := saveMemo(opts.Store, memo, res, hasFixes); err != nil {
			res.CacheErr = err
		}
	}
	if !opts.CollectFixes {
		res.Fixes = nil
		res.PkgNames = nil
		res.FileHashes = nil
	}
	return res, err
}

func runGraph(ctx context.Context, env Env, pkgs []*Package, opts Options, wantMemoFixes bool) (Result, bool, error) {
	g, errs := newGraph(env, pkgs, opts)
	if len(errs) > 0 {
		return Result{Errors: errs}, false, nil
	}
	if g.roots == 0 {
		return Result{}, false, fmt.Errorf("no Go package matches %s in %s", strings.Join(opts.Patterns, " "), opts.Dir)
	}
	defer g.stopBackgroundExport()
	errs, fatal := g.compileCgo(ctx)
	if fatal != nil {
		return Result{}, false, fatal
	}
	if len(errs) > 0 {
		return Result{Errors: errs, Broken: g.brokenIDs(), BrokenDirs: g.brokenDirs()}, false, nil
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	g.anSem = make(chan struct{}, workers)
	g.planExports()
	g.scanPrintf(workers)
	if u := opts.Universe; u != nil && opts.Levers.SharedImports {
		u.mu.Lock()
		defer u.mu.Unlock()
		g.fset = u.reset()
		g.universe = u
		defer u.keep(g.nodes)
	}
	g.startSaves()
	g.schedule(ctx, workers)
	g.waitSaves()
	res, hasFixes := g.result(wantMemoFixes)
	return res, hasFixes, ctx.Err()
}

type mode uint8

const (
	modeSig mode = iota
	modeFacts
	modeFull
)

func (m mode) String() string { return [...]string{"sig", "facts", "full"}[m] }

type graph struct {
	stopExport context.CancelFunc
	confs      *confDigests
	env        Env
	opts       Options
	nodes      []*node
	byID       map[string]*node
	byTypes    sync.Map
	facts      []*analysis.Analyzer
	roots      int
	uncompiled bool
	noCgo      []string
	stdCgo     stdCgo
	mu         sync.Mutex
	errs       []failure
	stats      Stats
	report     map[*analysis.Analyzer]string
	budget     *budget
	anSem      chan struct{}
	saveCh     chan saveTask
	saveWG     sync.WaitGroup
	fset       *token.FileSet

	factTypes map[string]reflect.Type
	factsKey  string
	plans     map[string]*runPlan
	outScope  *runPlan

	universe   *Universe
	want       *wantSet
	vendorDirs []string

	exports exportSource
	loaded  atomic.Int64

	loadCfgOnce   sync.Once
	loadCfg       load.Config
	dirKnownGo    map[string]map[string]bool
	dirExtras     sync.Map
	extraFileSums sync.Map

	cacheErr atomic.Pointer[error]
	noSave   atomic.Bool
	illTyped atomic.Bool
	cut      atomic.Bool
}

func newGraph(env Env, pkgs []*Package, opts Options) (*graph, []error) {
	g := &graph{env: env, opts: opts, byID: map[string]*node{}, report: map[*analysis.Analyzer]string{}, budget: newBudget(opts.Budget), fset: token.NewFileSet(), confs: newConfDigests(opts.Staticcheck == nil)}
	var enabled []*analysis.Analyzer
	for _, a := range opts.Analyzers {
		enabled = append(enabled, a.Analyzer)
		g.report[a.Analyzer] = a.Name
	}
	if opts.Levers.ScopedFacts {
		g.facts = factAnalyzers(enabled)
	} else {
		var all []*analysis.Analyzer
		for _, n := range Names() {
			all = append(all, Registry[n].Analyzer)
		}
		g.facts = factAnalyzers(append(all, enabled...))
	}
	g.factTypes = factTypesOf(append(enabled, g.facts...))
	for _, f := range []string{env.GoWork, env.GoMod} {
		if f != "" && f != "off" && f != os.DevNull {
			g.vendorDirs = append(g.vendorDirs, filepath.Join(filepath.Dir(f), "vendor")+string(filepath.Separator))
		}
	}
	g.factsKey, g.plans = runKey(g.facts, nil), map[string]*runPlan{}
	var errs []failure
	tested := map[string]bool{}
	for _, p := range pkgs {
		if p.ForTest != "" && p.Path() == p.ForTest && !p.DepOnly {
			tested[p.ForTest] = true
		}
	}
	for _, p := range pkgs {
		if skipPackage(p) {
			continue
		}
		if p.Error != nil {
			errs = append(errs, failure{p.ID, fmt.Errorf("%s: %s", p.ID, strings.TrimSpace(p.Error.Err))})
			continue
		}
		immutable := p.Standard || env.ModCache != "" && strings.HasPrefix(p.Dir, env.ModCache+string(filepath.Separator)) && p.Module != nil && p.Module.Version != ""
		if p.Dir != "" && !immutable {
			if g.dirKnownGo == nil {
				g.dirKnownGo = make(map[string]map[string]bool)
			}
			known := g.dirKnownGo[p.Dir]
			if known == nil {
				known = make(map[string]bool, len(p.GoFiles)+len(p.CgoFiles)+len(p.TestGoFiles)+len(p.XTestGoFiles))
				g.dirKnownGo[p.Dir] = known
			}
			for _, list := range [][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles} {
				for _, f := range list {
					if !strings.ContainsRune(f, filepath.Separator) {
						known[f] = true
					} else if filepath.Dir(f) == p.Dir {
						known[filepath.Base(f)] = true
					}
				}
			}
		}
		n := &node{pkg: p, g: g, mode: modeSig, types: types.NewPackage(p.Path(), p.Name)}
		if len(g.facts) > 0 {
			n.mode = modeFacts
		}
		if !p.DepOnly && !tested[p.ID] {
			n.root = true
			g.roots++
		}
		g.byID[p.ID] = n
		if opts.Levers.SharedImports {
			g.byTypes.Store(n.types, n)
		}
		g.nodes = append(g.nodes, n)
	}
	if len(errs) > 0 {
		return nil, sorted(errs)
	}
	for _, n := range g.nodes {
		for _, id := range slices.Concat(n.pkg.Imports, cgoImplicit(n.pkg)) {
			if d := g.byID[id]; d != nil && !slices.Contains(n.deps, d) {
				n.deps = append(n.deps, d)
				d.dependents = append(d.dependents, n)
			}
		}
		slices.SortFunc(n.deps, func(a, b *node) int { return strings.Compare(a.pkg.ID, b.pkg.ID) })
		n.pending.Store(int64(len(n.deps)))
	}
	for _, n := range g.nodes {
		n.remUsers.Store(int64(len(n.dependents) + 1))
	}
	inScope := g.contextcheckScope(pkgs)
	for _, n := range g.nodes {
		switch {
		case n.root:
			g.plan(n)
		case inScope(n.pkg.Path()):
			n.run, n.runKey = g.facts, g.factsKey
		default:
			g.planOutOfScope(n)
		}
	}
	if !acyclic(g.nodes) {
		return nil, []error{errors.New("import cycle in the package graph")}
	}
	slices.SortFunc(g.nodes, lptCompare)
	for _, n := range g.nodes {
		if len(n.dependents) > 1 {
			slices.SortFunc(n.dependents, lptCompare)
		}
	}
	g.stats.Packages, g.stats.Roots = len(g.nodes), g.roots
	return g, nil
}

func lptCompare(a, b *node) int {
	if c := cmp.Compare(b.mode, a.mode); c != 0 {
		return c
	}
	if c := cmp.Compare(b.fileCount(), a.fileCount()); c != 0 {
		return c
	}
	return strings.Compare(a.pkg.ID, b.pkg.ID)
}

func cgoImplicit(p *Package) []string {
	if len(p.CgoFiles) == 0 {
		return nil
	}
	var out []string
	if path := p.Path(); !p.Standard || path != "runtime/cgo" {
		out = append(out, "runtime/cgo")
	}
	if path := p.Path(); !p.Standard || (path != "runtime/cgo" && path != "runtime/race" && path != "runtime/msan" && path != "runtime/asan") {
		out = append(out, "syscall")
	}
	return out
}

func (g *graph) compileCgo(ctx context.Context) ([]error, error) {
	var need, deps []*node
	for _, n := range g.nodes {
		switch {
		case len(n.pkg.CgoFiles) == 0:
		case n.mode == modeFull:
			need = append(need, n)
		case !n.pkg.Standard:
			deps = append(deps, n)
		case n.mode == modeFacts:
			g.stdCgo.paths = append(g.stdCgo.paths, n.pkg.Path())
		}
	}
	if len(need) == 0 && len(deps) == 0 {
		return nil, nil
	}
	c, ok := g.opts.Loader.(Compiler)
	if !ok {
		if len(need) == 0 {
			return nil, nil
		}
		return []error{fmt.Errorf("%s: cgo files need the cgo preprocessor, which this loader cannot run; set CGO_ENABLED=0 to check the pure Go files", need[0].pkg.ID)}, nil
	}
	nodes := append(need[:len(need):len(need)], deps...)
	required := len(need) > 0
	if err := g.exportCgoImports(ctx, nodes); err != nil {
		return nil, err
	}
	cc, ok := plainCgoCompiler(g.opts.Loader)
	if ok && g.opts.NoTests {
		return g.compileCgoBatch(ctx, nodes, required, cc.CompileWithoutTests)
	}
	if !ok {
		return g.compileCgoBatch(ctx, nodes, required, c.Compile)
	}
	tested := make(map[string]bool)
	for _, n := range g.nodes {
		if n.pkg.ID != n.pkg.Path() {
			tested[n.pkg.Path()] = true
		}
		if n.pkg.ForTest != "" {
			tested[n.pkg.ForTest] = true
		}
	}
	var plain, withTests []*node
	for _, n := range nodes {
		if n.root || !n.pkg.DepOnly || tested[n.pkg.Path()] {
			withTests = append(withTests, n)
		} else {
			plain = append(plain, n)
		}
	}
	if errs, err := g.compileCgoBatch(ctx, plain, required, cc.CompileWithoutTests); len(errs) > 0 || err != nil {
		return errs, err
	}
	return g.compileCgoBatch(ctx, withTests, required, c.Compile)
}

func (g *graph) compileCgoBatch(ctx context.Context, nodes []*node, required bool, compile func(context.Context, string, []string) (map[string][]string, error)) ([]error, error) {
	if len(nodes) == 0 {
		return nil, nil
	}
	var paths []string
	for _, n := range nodes {
		if !slices.Contains(paths, n.pkg.Path()) {
			paths = append(paths, n.pkg.Path())
		}
	}
	compiled, err := compile(ctx, g.opts.Dir, paths)
	var failed *CompileError
	if err != nil && !errors.As(err, &failed) {
		if fatal := compileFailure(err); fatal != nil {
			return nil, fatal
		}
		if !required {
			g.uncompiled = true
			return nil, nil
		}
		return []error{fmt.Errorf("cgo preprocessing: %w", err)}, nil
	}
	var errs []error
	for _, n := range nodes {
		if files := g.cgoFiles(compiled, n.pkg); len(files) > 0 {
			n.pkg.Compiled = files
			continue
		}
		if n.mode == modeFull {
			msg := "the cgo preprocessor returned no files"
			if failed != nil && failed.Packages[n.pkg.Path()] != "" {
				msg = failed.Packages[n.pkg.Path()]
			}
			errs = append(errs, fmt.Errorf("cgo preprocessing: %s: %s", n.pkg.ID, msg))
			g.noCgo = append(g.noCgo, n.pkg.ID)
			continue
		}
		g.uncompiled = true
		g.noCgo = append(g.noCgo, n.pkg.ID)
	}
	return errs, nil
}

type stdCgo struct {
	once   sync.Once
	paths  []string
	files  map[string][]string
	missed atomic.Bool
}

func (g *graph) compileStd(ctx context.Context, n *node) bool {
	c, ok := g.opts.Loader.(Compiler)
	if !ok {
		return true
	}
	s := &g.stdCgo
	s.once.Do(func() {
		if std, ok := standardCompiler(g.opts.Loader); ok {
			s.files, _ = std.CompileStandard(ctx, g.opts.Dir, s.paths, g.stdCgoNeedsTests(s.paths))
			return
		}
		compile := c.Compile
		if plain, ok := plainCgoCompiler(g.opts.Loader); ok && !g.stdCgoNeedsTests(s.paths) {
			compile = plain.CompileWithoutTests
		}
		s.files, _ = compile(ctx, g.opts.Dir, s.paths)
	})
	if files := s.files[n.pkg.ID]; len(files) > 0 {
		n.pkg.Compiled = files
		return true
	}
	s.missed.Store(true)
	return false
}

func (g *graph) stdCgoNeedsTests(paths []string) bool {
	for _, n := range g.nodes {
		p := n.pkg
		if p.ForTest != "" && slices.Contains(paths, p.ForTest) {
			return true
		}
		if path := p.Path(); (n.root || !p.DepOnly || p.ID != path) && slices.Contains(paths, path) {
			return true
		}
	}
	return false
}

func (g *graph) contextcheckScope(pkgs []*Package) func(string) bool {
	if !slices.ContainsFunc(g.facts, func(a *analysis.Analyzer) bool { return a.Name == contextcheckName }) {
		return func(string) bool { return true }
	}
	var linted []string
	for _, p := range pkgs {
		if !p.DepOnly {
			linted = append(linted, p.Path())
		}
	}
	return ContextcheckScope(linted)
}

func (g *graph) planOutOfScope(n *node) {
	if g.outScope == nil {
		kept := slices.DeleteFunc(slices.Clone(g.facts), func(a *analysis.Analyzer) bool { return a.Name == contextcheckName })
		run := factAnalyzers(kept)
		g.outScope = &runPlan{run: run, key: runKey(run, nil)}
	}
	n.run, n.runKey = g.outScope.run, g.outScope.key
	if len(n.run) == 0 {
		n.mode = modeSig
	}
}

func (g *graph) plan(n *node) {
	imports := map[string]bool{n.pkg.Path(): true}
	for _, d := range n.deps {
		imports[d.pkg.Path()] = true
	}
	var reporters []*analysis.Analyzer
	for _, a := range g.opts.Analyzers {
		if !g.opts.Levers.Prefilter || a.Imports == nil || slices.ContainsFunc(a.Imports, func(p string) bool { return imports[p] }) {
			reporters = append(reporters, a.Analyzer)
		}
	}
	if len(reporters) == 0 {
		g.stats.Prefilter++
		n.run, n.runKey = g.facts, g.factsKey
		return
	}
	n.mode = modeFull
	sig := make([]byte, 0, len(reporters)*8)
	for _, a := range reporters {
		sig = fmt.Appendf(sig, "%p;", a)
	}
	p, ok := g.plans[string(sig)]
	if !ok {
		p = &runPlan{reports: map[*analysis.Analyzer]bool{}}
		for _, a := range reporters {
			p.reports[a] = true
		}
		p.run = closure(append(append([]*analysis.Analyzer{}, reporters...), g.facts...))
		p.key = runKey(p.run, p.reports)
		g.plans[string(sig)] = p
	}
	n.run, n.reports, n.runKey = p.run, p.reports, p.key
}

type runPlan struct {
	run     []*analysis.Analyzer
	reports map[*analysis.Analyzer]bool
	key     string
}

func runKey(run []*analysis.Analyzer, reports map[*analysis.Analyzer]bool) string {
	var b bytes.Buffer
	for _, a := range run {
		write(&b, a.Name, rule.VersionOf(a.Name), strconv.FormatBool(reports[a]))
	}
	return b.String()
}

func acyclic(nodes []*node) bool {
	left := make(map[*node]int, len(nodes))
	var queue []*node
	for _, n := range nodes {
		left[n] = len(n.deps)
		if left[n] == 0 {
			queue = append(queue, n)
		}
	}
	seen := 0
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		seen++
		for _, d := range n.dependents {
			left[d]--
			if left[d] == 0 {
				queue = append(queue, d)
			}
		}
	}
	return seen == len(nodes)
}

type failure struct {
	id  string
	err error
}

func sorted(fs []failure) []error {
	slices.SortStableFunc(fs, func(a, b failure) int { return strings.Compare(a.id, b.id) })
	out := make([]error, len(fs))
	for i, f := range fs {
		out[i] = f.err
	}
	return out
}

func (g *graph) fail(id string, err error) {
	g.mu.Lock()
	g.errs = append(g.errs, failure{id, err})
	g.mu.Unlock()
}

func skipPackage(p *Package) bool {
	return p.Name == "main" && strings.HasSuffix(p.ID, ".test") || p.ID == "unsafe"
}

func (g *graph) hasAllFixes() bool {
	if g.opts.CollectFixes {
		return true
	}
	if g.opts.Store == nil {
		return false
	}
	for _, n := range g.nodes {
		if n.mode == modeFull && n.fixable() && n.hit && (!n.fixesSaved || n.hasFixes) {
			return false
		}
	}
	return true
}

func (g *graph) result(wantMemoFixes bool) (Result, bool) {
	seen := map[port.Finding]bool{}
	var out []port.Finding
	var fixes []port.FindingFix
	var pkgNames map[string]map[string]string
	var fileHashes map[string][32]byte
	collectFixes := g.opts.CollectFixes || (wantMemoFixes && g.hasAllFixes())
	for _, n := range g.nodes {
		if n.mode != modeFull {
			continue
		}
		if !collectFixes || len(n.fixes) == 0 {
			out = appendUnique(out, seen, n.findings)
			continue
		}
		before := len(fixes)
		out, fixes = appendUniqueWithFixes(out, fixes, seen, n.findings, n.fixes)
		if len(fixes) > before {
			if len(n.pkgNames) > 0 {
				if pkgNames == nil {
					pkgNames = make(map[string]map[string]string)
				}
				dir := filepath.Clean(n.pkg.Dir)
				dst := pkgNames[dir]
				if dst == nil {
					dst = make(map[string]string, len(n.pkgNames))
					pkgNames[dir] = dst
				}
				maps.Copy(dst, n.pkgNames)
			}
			if len(n.fileHashes) > 0 {
				if fileHashes == nil {
					fileHashes = make(map[string][32]byte)
				}
				maps.Copy(fileHashes, n.fileHashes)
			}
		}
	}
	if len(fixes) == 0 {
		port.SortFindings(out)
	} else {
		out, fixes = sortFindingsWithFixes(out, fixes)
	}
	var checked []string
	for _, n := range g.nodes {
		if n.hit {
			g.stats.Hits++
		} else if n.checked {
			g.stats.Checked++
			checked = append(checked, n.pkg.ID)
		}
		if n.depErrors {
			g.stats.DepErrors++
		}
	}
	slices.Sort(checked)
	g.stats.Exported = int(g.loaded.Load())
	r := Result{Findings: out, Fixes: fixes, PkgNames: pkgNames, FileHashes: fileHashes, Checked: checked, Broken: g.brokenIDs(), BrokenDirs: g.brokenDirs(), Errors: sorted(g.errs), Stats: g.stats, Uncompiled: g.uncompiled || g.stdCgo.missed.Load(), Cut: g.cut.Load()}
	if e := g.cacheErr.Load(); e != nil {
		r.CacheErr = *e
	}
	return r, collectFixes
}

func (g *graph) brokenDirs() []string {
	broken := map[string]bool{}
	for _, id := range g.brokenIDs() {
		broken[id] = true
	}
	var dirs []string
	for _, n := range g.nodes {
		if broken[n.pkg.ID] && n.pkg.Dir != "" {
			dirs = append(dirs, n.pkg.Dir)
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

func (g *graph) brokenIDs() []string {
	ids := slices.Clone(g.noCgo)
	for _, f := range g.errs {
		ids = append(ids, f.id)
	}
	for _, n := range g.nodes {
		if n.depErrors {
			ids = append(ids, n.pkg.ID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func appendUnique(out []port.Finding, seen map[port.Finding]bool, fs []finding) []port.Finding {
	keep := false
	for _, f := range fs {
		k := f.finding()
		if k.IsRelated() {
			if keep {
				out = append(out, k)
			}
			continue
		}
		id := k
		id.Seq = 0
		keep = !seen[id]
		if keep {
			seen[id] = true
			out = append(out, k)
		}
	}
	return out
}

func appendUniqueWithFixes(out []port.Finding, fixes []port.FindingFix, seen map[port.Finding]bool, fs []finding, nodeFixes []port.FindingFix) ([]port.Finding, []port.FindingFix) {
	byIdx := make(map[int][]port.SuggestedFix, len(nodeFixes))
	for _, ff := range nodeFixes {
		byIdx[ff.Finding] = ff.Fixes
	}
	keep := false
	for i, f := range fs {
		k := f.finding()
		if k.IsRelated() {
			if keep {
				out = append(out, k)
			}
			continue
		}
		id := k
		id.Seq = 0
		keep = !seen[id]
		if keep {
			seen[id] = true
			idx := len(out)
			out = append(out, k)
			if sfs := byIdx[i]; len(sfs) > 0 {
				fixes = append(fixes, port.FindingFix{Finding: idx, Fixes: sfs})
			}
		}
	}
	return out, fixes
}

func sortFindingsWithFixes(out []port.Finding, fixes []port.FindingFix) ([]port.Finding, []port.FindingFix) {
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return port.CompareFindings(&out[order[i]], &out[order[j]]) < 0
	})
	sortedOut := make([]port.Finding, len(out))
	remap := make([]int, len(out))
	for newIdx, oldIdx := range order {
		sortedOut[newIdx] = out[oldIdx]
		remap[oldIdx] = newIdx
	}
	for i := range fixes {
		fixes[i].Finding = remap[fixes[i].Finding]
	}
	slices.SortFunc(fixes, func(a, b port.FindingFix) int {
		return cmp.Compare(a.Finding, b.Finding)
	})
	return sortedOut, fixes
}

func withoutTests(pkgs []*Package) []*Package {
	byID := make(map[string]*Package, len(pkgs))
	for _, p := range pkgs {
		byID[p.ID] = p
	}
	keep := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		p := byID[id]
		if p == nil || keep[id] {
			return
		}
		keep[id] = true
		for _, dep := range slices.Concat(p.Imports, cgoImplicit(p)) {
			visit(dep)
		}
	}
	for _, p := range pkgs {
		if p.ForTest == "" && !p.DepOnly && (p.Name != "main" || !strings.HasSuffix(p.ID, ".test")) {
			visit(p.ID)
		}
	}
	return slices.DeleteFunc(slices.Clone(pkgs), func(p *Package) bool { return !keep[p.ID] })
}
