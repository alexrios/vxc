package mutate

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/mutate/cache"
	"github.com/versatile-sh/vxc/audit/report"
)

type testInfo struct {
	Name   string
	Wall   time.Duration
	Proc   time.Duration
	Failed bool
}

type pkgRun struct {
	opts         Options
	slice        time.Time
	unverMu      sync.Mutex
	unverified   map[int]bool
	held         map[int]bool
	restrict     map[int]bool
	verifyEnd    time.Time
	admitted     atomic.Int32
	mod          *modRun
	tmp          string
	pkg          golist.Package
	firstID      int
	sites        []site
	siteKeys     []string
	mutants      []report.Mutant
	result       report.PackageResult
	tests        []report.TestResult
	covering     [][]testID
	coverageDone bool
	infos        []testInfo
	wholeWall    time.Duration
	baseRSS      int64
	parallelism  float64
	overhead     time.Duration
	blocks       map[string][]int
	mutBinary    string
	arid         int
	scope        []bool
	hit          []bool
	nondet       map[string]bool
	flakyTests   map[string]bool
	killedBy     [][]testID
	reaching     map[string]bool
	others       []string
	total        int
	cache        *cache.File
	digest       string
	hasTests     bool
	tester       bool
	contended    map[int]bool
	soloKilled   map[int]bool
	rerunHook    func(task) taskResult
	mapOrder     map[int]bool
	voted        map[int]bool
	blind        []testID

	constSites  []rebuildSite
	constSrcs   map[string][]byte
	constLoaded bool
	bad         *unusable
	dropped     int
	droppedAt   []report.DroppedSite
	cut         int
	untimed     bool
	unprepared  bool
	stackMu     sync.Mutex
	voteCPU     atomic.Int64
	voteWall    atomic.Int64
}

func (p *pkgRun) load(firstID int) (map[string]string, error) {
	if err := os.MkdirAll(p.tmp, 0o755); err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	p.firstID = firstID
	p.hasTests = len(p.pkg.TestGoFiles)+len(p.pkg.XTestGoFiles) > 0
	p.result = report.PackageResult{Path: p.pkg.ImportPath, Dir: p.rel(p.pkg.Dir)}
	files, err := p.rewriteAll()
	if err != nil {
		p.fail(err.Error())
		return nil, nil
	}
	p.dedupeKeys()
	p.initMutants()
	for _, s := range p.sites {
		p.siteKeys = append(p.siteKeys, s.Key)
	}
	if len(p.sites) == 0 {
		p.result.Skipped = "no functions to mutate"
	}
	return files, nil
}

type buildOutcome struct {
	reason string
	err    error
}

func (p *pkgRun) prepareTests(ctx context.Context, built buildOutcome) error {
	reason, err := built.reason, built.err
	if err != nil {
		return err
	}
	if reason != "" {
		p.markBad(report.CompileError, reason, true)
		return nil
	}
	reason, err = p.baseline(ctx)
	if err != nil {
		return err
	}
	if reason != "" {
		p.markBad(report.Skipped, reason, reason != "no tests")
		return nil
	}
	if p.defersTiming() {
		p.mod.registerWalls(p)
		p.untimed = true
		return nil
	}
	return p.measureTiming(ctx)
}

func (p *pkgRun) measureTiming(ctx context.Context) error {
	if err := p.measureInProcess(ctx); err != nil {
		return err
	}
	p.mod.registerWalls(p)
	p.tuneJobs()
	p.probeConcurrency(ctx)
	return nil
}

func (p *pkgRun) markBad(status report.Status, reason string, poison bool) {
	p.bad = &unusable{status: status, reason: reason, poison: poison}
	p.result.Skipped = reason
	if poison {
		p.result.Errors = append(p.result.Errors, reason)
	}
}

func (p *pkgRun) fail(reason string) {
	p.result.Skipped = reason
	p.result.Errors = append(p.result.Errors, reason)
}

func (p *pkgRun) unchanged() string {
	return "unchanged since " + p.opts.Since
}

func (p *pkgRun) dedupeKeys() {
	seen := map[string]int{}
	for i := range p.sites {
		key := p.sites[i].Key
		seen[key]++
		if n := seen[key]; n > 1 {
			p.sites[i].Key = digestOf(key, n)[:16]
		}
	}
}

func (p *pkgRun) rel(path string) string {
	r, err := filepath.Rel(p.opts.Root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(r)
}

func (p *pkgRun) readSources() (map[string][]byte, error) {
	srcs := map[string][]byte{}
	for _, name := range p.pkg.GoFiles {
		src, err := os.ReadFile(filepath.Join(p.pkg.Dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		srcs[name] = src
	}
	return srcs, nil
}

func (p *pkgRun) rewriteConfig(srcs map[string][]byte) (rewriteConfig, error) {
	cfg := rewriteConfig{ops: p.opts.ops, arid: p.opts.Arid}
	if !cfg.ops.Typed() {
		return cfg, nil
	}
	typed, err := p.typeCheck(srcs)
	cfg.typed = typed
	return cfg, err
}

func (p *pkgRun) rewriteAll() (map[string]string, error) {
	srcs, err := p.readSources()
	if err != nil {
		return nil, err
	}
	cfg, err := p.rewriteConfig(srcs)
	if err != nil {
		return nil, err
	}
	rws := map[string]*rewritten{}
	var others []string
	next := p.firstID
	for _, name := range p.pkg.GoFiles {
		rw, err := rewriteSource(p.pkg.ImportPath, name, srcs[name], next, cfg)
		if err != nil {
			return nil, err
		}
		others = append(others, rw.Others...)
		p.arid += rw.Arid
		next += len(rw.Sites)
		if len(rw.Sites) > 0 {
			rws[name] = &rw
		}
	}
	p.total = next - p.firstID
	if cfg.typed != nil && cfg.ops.Extended() {
		p.dropped = p.validate(cfg.typed, srcs, rws)
	}
	return p.writeRewrites(srcs, rws, others)
}

func (p *pkgRun) writeRewrites(srcs map[string][]byte, rws map[string]*rewritten, others []string) (map[string]string, error) {
	replace := map[string]string{}
	var sites []site
	for _, name := range p.pkg.GoFiles {
		rw := rws[name]
		if rw == nil || len(rw.Sites) == 0 {
			continue
		}
		orig, dst := filepath.Join(p.pkg.Dir, name), filepath.Join(p.tmp, "src", name)
		if err := engine.WriteFile(dst, rw.Src); err != nil {
			return nil, err
		}
		replace[orig] = dst
		if p.opts.OneBuild {
			p.mod.posMaps[path.Join(p.pkg.ImportPath, name)] = engine.NewPosMap(rw.orig, rw.Src, rw.spans)
		}
		sites = append(sites, rw.Sites...)
	}
	p.others, p.sites = others, sites
	if len(sites) == 0 {
		return nil, nil
	}
	gen := filepath.Join(p.tmp, "src", engine.MutantFileName)
	if err := engine.WriteFile(gen, engine.MutantFileSource(p.pkg.Name)); err != nil {
		return nil, err
	}
	replace[filepath.Join(p.pkg.Dir, engine.MutantFileName)] = gen
	return replace, nil
}

func (p *pkgRun) initMutants() {
	p.mutants = make([]report.Mutant, len(p.sites))
	p.covering = make([][]testID, len(p.sites))
	p.hit = make([]bool, len(p.sites))
	p.killedBy = make([][]testID, len(p.sites))
	for i, s := range p.sites {
		p.mutants[i] = report.Mutant{
			ID:          s.ID,
			Package:     p.pkg.ImportPath,
			Key:         s.Key,
			Function:    s.Function,
			File:        p.rel(filepath.Join(p.pkg.Dir, s.File)),
			Line:        s.At,
			Column:      s.Col,
			Operator:    s.Operator,
			Original:    s.Original,
			Replacement: s.Replacement,
		}
	}
	for i := range p.mutants {
		if m := &p.mutants[i]; m.Operator == engine.Extreme && m.Original == "" {
			m.Original, m.Replacement = m.Function, "body replaced by a zero-value return"
		}
	}
	p.result.Mutants = len(p.sites)
}

func (p *pkgRun) build(ctx context.Context) (string, error) {
	p.mutBinary = filepath.Join(p.tmp, "mut", engine.TestBinaryName(p.pkg.ImportPath))
	env := childEnv(p.opts.Env)
	type outcome struct {
		wall   time.Duration
		reason string
		err    error
	}
	var mut, cov outcome
	needCover := p.opts.Selection == "cover" && !p.opts.OneBuild
	var wg sync.WaitGroup
	if p.opts.nativeBuilder() {
		mut.wall, mut.reason, mut.err = p.buildSchemata(ctx, env)
		if needCover {
			cov.wall, cov.reason, cov.err = p.buildCover(ctx, env)
		}
	} else {
		wg.Go(func() {
			mut.wall, mut.reason, mut.err = goTestBuild(ctx, p.pkg.Dir, env, p.mutBinary, p.mod.buildArgs()...)
		})
		if needCover {
			wg.Go(func() {
				cov.wall, cov.reason, cov.err = goTestBuild(ctx, p.pkg.Dir, env, p.coverBinary(),
					p.opts.tagArgs("-cover", "-covermode=set", "-coverpkg="+p.mod.coverpkg)...)
			})
		}
	}
	wg.Wait()
	p.result.Builds = 1
	p.result.BuildMS = ms(mut.wall)
	if p.opts.Selection == "cover" && !p.opts.OneBuild {
		p.result.Builds = 2
		p.result.BuildMS += ms(cov.wall)
	}
	for _, o := range []outcome{mut, cov} {
		if o.err != nil {
			return "", o.err
		}
		if o.reason != "" {
			return o.reason, nil
		}
	}
	return "", nil
}

func (p *pkgRun) buildSchemata(ctx context.Context, env []string) (time.Duration, string, error) {
	if !p.opts.OneBuild {
		if wall, reason, ok := p.nativeTestBinary(ctx, "mut", p.mutBinary, p.mod.schemataInstrument()); ok {
			return wall, reason, nil
		}
	}
	return goTestBuild(ctx, p.pkg.Dir, env, p.mutBinary, p.mod.buildArgs()...)
}

func (p *pkgRun) buildCover(ctx context.Context, env []string) (time.Duration, string, error) {
	if wall, reason, ok := p.nativeTestBinary(ctx, "cover", p.coverBinary(), p.mod.coverInstrument()); ok {
		return wall, reason, nil
	}
	return goTestBuild(ctx, p.pkg.Dir, env, p.coverBinary(),
		p.opts.tagArgs("-cover", "-covermode=set", "-coverpkg="+p.mod.coverpkg)...)
}

func (p *pkgRun) coverBinary() string {
	if p.opts.OneBuild {
		return p.mutBinary
	}
	return filepath.Join(p.tmp, "cover", engine.TestBinaryName(p.pkg.ImportPath))
}

func goTestBuild(ctx context.Context, dir string, env []string, out string, extra ...string) (time.Duration, string, error) {
	return buildTestBinary(ctx, dir, env, out, false, extra...)
}

func goTestBuildNiced(ctx context.Context, dir string, env []string, out string, extra ...string) (time.Duration, string, error) {
	return buildTestBinary(ctx, dir, env, out, true, extra...)
}

func buildTestBinary(ctx context.Context, dir string, env []string, out string, niced bool, extra ...string) (time.Duration, string, error) {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 0, "", fmt.Errorf("mkdir: %w", err)
	}
	args := append([]string{"test", "-c", "-vet=off"}, extra...)
	args = append(args, "-o", out)
	name := "go"
	if niced {
		name, args = lowPriority(name, args)
	}
	res := runCommand(ctx, dir, env, 0, name, args...)
	if res.Err != nil {
		return res.Wall, "", fmt.Errorf("go test -c: %w", res.Err)
	}
	if res.Failed {
		return res.Wall, engine.FirstErrorLine(res.Out), nil
	}
	return res.Wall, "", nil
}
