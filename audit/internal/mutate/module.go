package mutate

import (
	"cmp"
	"context"
	"fmt"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
	"github.com/versatile-sh/vxc/test/build"
)

type siteRef struct {
	p *pkgRun
	i int
}

type unusable struct {
	status report.Status
	reason string
	poison bool
}

type modRun struct {
	timer      func(context.Context, *pkgRun) error
	opts       Options
	dir        string
	pkgs       []*pkgRun
	byPath     map[string]*pkgRun
	changes    changeSet
	testScope  map[testID]bool
	overlay    string
	replace    map[string]string
	objs       *build.Objects
	objsOnce   sync.Once
	coverpkg   string
	posMaps    map[string]*engine.PosMap
	where      map[int]siteRef
	byFile     map[string][]int
	byPos      map[string][]int
	walls      map[testID]time.Duration
	procs      map[testID]time.Duration
	prune      *report.Prune
	pinned     []report.PinnedTest
	candidates []report.DeletionCandidate
	nextID     int
	blockIdx   blockIndex
	operator   string
	unsafe     map[testID]bool
	scratch    atomic.Int64
	ctx        context.Context
	importOnce sync.Once
	riskOnce   sync.Once
	risk       *riskGraph
	clockOnce  sync.Once
	clock      *riskGraph
	fpOnce     sync.Once
	fp         *footprint
	stateOnce  sync.Once
	state      *riskGraph
	fset       *token.FileSet
	imp        types.Importer
}

func groupRuns(opts Options, runs []*pkgRun) [][]*pkgRun {
	var groups [][]*pkgRun
	index := map[string]int{}
	for _, r := range runs {
		dir := moduleDir(r.pkg.Dir)
		if opts.Scope == "package" || dir == "" {
			groups = append(groups, []*pkgRun{r})
			continue
		}
		gi, ok := index[dir]
		if !ok {
			gi = len(groups)
			index[dir] = gi
			groups = append(groups, nil)
		}
		groups[gi] = append(groups[gi], r)
	}
	return groups
}

func moduleDir(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func (m *modRun) run(ctx context.Context) error {
	var err error
	m.ctx = ctx
	traceSpan("rewrite", func() { err = m.prepare() })
	if err != nil {
		return err
	}
	if !m.hasWork() {
		return nil
	}
	m.opts.prog.plan(m.sitesTotal())
	ctx, cancel := m.bound(ctx)
	defer cancel()
	m.ctx = ctx
	if m.changes != nil {
		if done, err := m.scopeByLines(); err != nil || done {
			return err
		}
	}
	if m.opts.pastDeadline() {
		return nil
	}
	if m.opts.Enumerate {
		return m.enumerate()
	}
	m.markTesters(ctx)
	m.openCache(ctx)
	switch {
	case m.fullHit():
		m.useCache()
	case m.overlaps():
		return m.runOverlapped(ctx)
	default:
		if err := m.buildAndBaseline(ctx, nil); err != nil {
			return err
		}
		for _, p := range m.pkgs {
			p.coverageDone = true
		}
	}
	return m.finish(ctx)
}

func (m *modRun) prepare() error {
	m.byPath = map[string]*pkgRun{}
	m.posMaps = map[string]*engine.PosMap{}
	replace := map[string]string{}
	next := m.nextID
	for _, p := range m.pkgs {
		p.mod = m
		m.byPath[p.pkg.ImportPath] = p
		files, err := p.load(next)
		m.opts.prog.step()
		if err != nil {
			return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
		}
		for src, dst := range files {
			replace[src] = dst
		}
		next += p.total
	}
	m.nextID = next
	if !m.hasWork() {
		return nil
	}
	overlay, err := engine.WriteOverlay(filepath.Join(m.dir, "overlay.json"), replace)
	m.overlay = overlay
	m.replace = replace
	return err
}

func (m *modRun) hasWork() bool {
	if m.sitesTotal() > 0 {
		return true
	}
	for _, p := range m.pkgs {
		if p.hasConstSites() {
			return true
		}
	}
	return false
}

func (m *modRun) sitesTotal() int {
	n := 0
	for _, p := range m.pkgs {
		n += len(p.sites)
	}
	return n
}

func (m *modRun) scopeByLines() (bool, error) {
	m.testScope = map[testID]bool{}
	for _, p := range m.pkgs {
		p.scope = p.lineScope()
		names, err := p.testNames(p.changedTestFiles())
		if err != nil {
			return false, err
		}
		for name := range names {
			m.testScope[testID{Pkg: p.pkg.ImportPath, Name: name}] = true
		}
	}
	if len(m.testScope) > 0 {
		return false, nil
	}
	m.testScope = nil
	for _, p := range m.pkgs {
		if len(p.sites) == 0 {
			continue
		}
		p.filter(p.scope)
		if len(p.sites) == 0 {
			p.result.Skipped = p.unchanged()
		}
	}
	return m.sitesTotal() == 0, nil
}

func (m *modRun) markTesters(ctx context.Context) {
	owners := map[string]bool{}
	for _, p := range m.pkgs {
		if len(p.sites) > 0 {
			owners[p.pkg.ImportPath] = true
			if !p.hasTests {
				p.result.Skipped = "no test files"
			}
		}
	}
	for _, p := range m.pkgs {
		p.tester = p.hasTests && (len(p.sites) > 0 || p.hasConstSites() || p.reaches(ctx, owners))
	}
}

func (p *pkgRun) reaches(ctx context.Context, owners map[string]bool) bool {
	linked, ok := p.linkedPackages(ctx)
	if !ok {
		return true
	}
	for name := range linked {
		if owners[name] {
			return true
		}
	}
	return false
}

func (p *pkgRun) linkedPackages(ctx context.Context) (map[string]bool, bool) {
	if p.opts.sourceLoader() {
		if pkgs := kitLoad(ctx, p.opts, p.pkg.Dir, []string{"."}, true); pkgs != nil {
			linked := map[string]bool{}
			for _, q := range pkgs {
				name, _, _ := strings.Cut(q.ImportPath, " ")
				linked[name] = true
			}
			return linked, true
		}
	}
	res := runCommand(ctx, p.pkg.Dir, childEnv(p.opts.Env), 0, "go", p.opts.goArgs("list", "-deps", "-test", "-f", "{{.ImportPath}}", ".")...)
	if res.Err != nil || res.Failed {
		return nil, false
	}
	linked := map[string]bool{}
	for _, line := range strings.Split(string(res.Out), "\n") {
		name, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		linked[name] = true
	}
	return linked, true
}

func (m *modRun) buildAndBaseline(ctx context.Context, prepared func(*pkgRun) error) error {
	m.indexSites()
	var testers []*pkgRun
	for _, p := range m.pkgs {
		if p.tester {
			testers = append(testers, p)
		}
	}
	m.opts.prog.enter("build and baseline", "packages", len(testers))
	prepEnd := m.prepDeadline()
	if m.opts.budgeted() {
		slices.SortStableFunc(testers, func(a, b *pkgRun) int { return cmp.Compare(a.sourceWeight(), b.sourceWeight()) })
	}
	builds := make([]chan buildOutcome, len(testers))
	var inflight sync.WaitGroup
	defer inflight.Wait()
	for i, done := range m.batchBuild(ctx, testers) {
		builds[i] = make(chan buildOutcome, 1)
		builds[i] <- done
	}
	start := func(i int) {
		if i >= len(testers) || builds[i] != nil {
			return
		}
		builds[i] = make(chan buildOutcome, 1)
		inflight.Go(func() {
			reason, err := testers[i].build(ctx)
			builds[i] <- buildOutcome{reason, err}
		})
	}
	start(0)
	for i, p := range testers {
		if i > 0 && m.prepExpired(prepEnd) {
			for _, rest := range testers[i:] {
				rest.unprepared = true
				rest.result.Skipped = "budget ran out before its tests were prepared"
			}
			m.opts.prog.note("budget: %d of %d packages left unprepared, their mutants are skipped", len(testers)-i, len(testers))
			break
		}
		built := <-builds[i]
		if !m.opts.Serial {
			start(i + 1)
		}
		prepCtx, cancelPrep := ctx, context.CancelFunc(func() {})
		if !prepEnd.IsZero() {
			prepCtx, cancelPrep = context.WithDeadline(ctx, prepEnd)
		}
		err := p.prepareTests(prepCtx, built)
		cancelPrep()
		if err != nil && ctx.Err() == nil && prepCtx.Err() != nil {
			for _, rest := range testers[i:] {
				rest.unprepared = true
				rest.result.Skipped = "budget ran out before its tests were prepared"
			}
			m.opts.prog.note("budget: package %s did not finish its preparation, %d of %d packages left unprepared", p.pkg.ImportPath, len(testers)-i, len(testers))
			break
		}
		if err != nil {
			return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
		}
		m.opts.prog.step()
		if prepared != nil {
			if err := prepared(p); err != nil {
				return err
			}
		}
		start(i + 1)
	}
	return nil
}

func (m *modRun) indexSites() {
	var paths []string
	m.where = map[int]siteRef{}
	m.byFile = map[string][]int{}
	m.byPos = map[string][]int{}
	for _, p := range m.pkgs {
		if len(p.sites) > 0 {
			paths = append(paths, p.pkg.ImportPath)
		}
		for i, s := range p.sites {
			m.where[s.ID] = siteRef{p: p, i: i}
			key := path.Join(p.pkg.ImportPath, s.File)
			if s.Operator == engine.Extreme {
				m.byFile[key] = append(m.byFile[key], s.ID)
				continue
			}
			m.byPos[key] = append(m.byPos[key], s.ID)
		}
	}
	m.coverpkg = strings.Join(paths, ",")
}

func (m *modRun) useCache() {
	for _, p := range m.pkgs {
		if p.tester {
			p.cachedInfos()
			m.registerWalls(p)
		}
	}
}

func (m *modRun) registerWalls(p *pkgRun) {
	if m.walls == nil {
		m.walls = map[testID]time.Duration{}
		m.procs = map[testID]time.Duration{}
	}
	for _, in := range p.infos {
		id := testID{Pkg: p.pkg.ImportPath, Name: in.Name}
		m.walls[id], m.procs[id] = in.Wall, in.Proc
	}
}

func (m *modRun) finish(ctx context.Context) error {
	if m.opts.ListOnly {
		m.listOnly()
		return nil
	}
	m.settleCached()
	var runnable []*pkgRun
	for _, p := range m.packagesByCost() {
		if len(p.sites) > 0 && !p.unprepared {
			runnable = append(runnable, p)
		}
	}
	m.opts.prog.enter("mutants", "mutant runs", 0)
	for k, p := range runnable {
		if err := m.mutatePackage(ctx, p, len(runnable)-k); err != nil {
			return err
		}
	}
	return m.conclude(ctx, runnable)
}

func (m *modRun) settleCached() {
	for _, p := range m.pkgs {
		p.applyHits()
		if had := len(p.sites) > 0; m.testScope != nil && had {
			p.restrictToScope(p.scope, m.testScope)
			if len(p.sites) == 0 {
				p.result.Skipped = p.unchanged()
			}
		}
	}
}

func (m *modRun) mutatePackage(ctx context.Context, p *pkgRun, remaining int) error {
	p.coverageDone = true
	if err := m.ensureTimed(ctx, p); err != nil {
		return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
	}
	now := m.opts.Clock.Now()
	p.verifyEnd = fairSlice(now, m.opts.Deadline, remaining)
	p.slice = p.verifyEnd
	if m.opts.budgeted() && now.Before(p.verifyEnd) {
		p.slice = now.Add(time.Duration(taskShare * float64(p.verifyEnd.Sub(now))))
	}
	if err := p.runMutants(ctx); err != nil {
		return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
	}
	if err := p.verify(ctx, false); err != nil {
		return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
	}
	p.deferHeld()
	return nil
}

func (m *modRun) conclude(ctx context.Context, runnable []*pkgRun) error {
	m.opts.prog.enter("verify", "packages", len(runnable))
	for _, p := range cheapestFirst(runnable) {
		if err := p.verify(ctx, true); err != nil {
			return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
		}
		m.opts.prog.step()
	}
	m.guard()
	for _, p := range m.pkgs {
		p.attachFixes()
	}
	m.aggregate()
	if m.opts.Prune {
		if err := m.pruneSuite(ctx); err != nil {
			return err
		}
	}
	for _, p := range m.pkgs {
		p.storeCache()
	}
	for _, p := range m.pkgs {
		if err := p.rebuildMutants(ctx); err != nil {
			return fmt.Errorf("package %s: %w", p.pkg.ImportPath, err)
		}
	}
	return nil
}

func (m *modRun) guard() {
	var poison *pkgRun
	for _, p := range m.pkgs {
		if p.bad != nil && p.bad.poison {
			poison = p
			break
		}
	}
	for _, p := range m.pkgs {
		for i := range p.mutants {
			p.degrade(i, poison)
		}
	}
}

func (p *pkgRun) degrade(i int, poison *pkgRun) {
	mu := &p.mutants[i]
	if mu.Status != report.Survived && mu.Status != report.NotCovered {
		return
	}
	switch {
	case p.bad != nil:
		p.reclassify(i, p.bad.status)
	case poison != nil:
		p.reclassify(i, report.Skipped)
		if p.result.Skipped == "" {
			p.fail(fmt.Sprintf("tests of %s unusable: %s", poison.pkg.ImportPath, poison.bad.reason))
		}
	}
}

func (p *pkgRun) reclassify(i int, status report.Status) {
	p.tally(p.mutants[i].Status, -1)
	p.mutants[i].Status = status
	p.tally(status, 1)
}

func (m *modRun) listOnly() {
	for _, p := range m.pkgs {
		p.applyHits()
		for i := range p.mutants {
			if p.hit[i] {
				continue
			}
			if len(p.covering[i]) == 0 {
				p.mutants[i].Status = report.NotCovered
			} else {
				p.mutants[i].Status = report.Skipped
			}
			p.count(p.mutants[i].Status)
		}
	}
}

func (m *modRun) enumerate() error {
	for _, p := range m.pkgs {
		for i := range p.mutants {
			p.mutants[i].Status = report.Skipped
		}
		if !p.hasTests || !p.constOps() {
			continue
		}
		sites, _, err := p.scanConsts()
		if err != nil {
			return err
		}
		for _, rs := range sites {
			m := p.rebuilt(rs, report.Skipped, nil, 0)
			m.ID = p.mod.nextID
			p.mod.nextID++
			p.mutants = append(p.mutants, *m)
			p.result.Mutants++
			p.result.Rebuilt++
		}
	}
	return nil
}
