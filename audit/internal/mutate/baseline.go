package mutate

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func (p *pkgRun) baseline(ctx context.Context) (string, error) {
	start := p.opts.Clock.Now()
	defer func() { p.result.CoverMS = ms(p.opts.Clock.Since(start)) }()
	if p.opts.Selection == "all" {
		return p.baselineAll(ctx)
	}
	return p.baselineCover(ctx)
}

func (p *pkgRun) listTests(ctx context.Context, binary string) ([]string, error) {
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env, engine.MutantEnv+"=0"), baselineTimeout, binary, "-test.list", ".")
	if res.Err != nil || res.Failed || res.TimedOut {
		return nil, fmt.Errorf("list tests: %w", listError(res))
	}
	var names []string
	for _, line := range strings.Split(string(res.Out), "\n") {
		line = strings.TrimSpace(line)
		if isTestName(line) {
			names = append(names, line)
		}
	}
	return names, nil
}

func listError(res cmdResult) error {
	if res.Err != nil {
		return res.Err
	}
	return fmt.Errorf("exit failure: %s", engine.FirstErrorLine(res.Out))
}

func (p *pkgRun) baselineAll(ctx context.Context) (string, error) {
	names, err := p.listTests(ctx, p.mutBinary)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "no tests", nil
	}
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env, engine.MutantEnv+"=0"), baselineTimeout, p.mutBinary, "-test.count=1")
	if res.Err != nil {
		return "", res.Err
	}
	if res.Failed || res.TimedOut {
		return "baseline fails: " + engine.FirstErrorLine(res.Out), nil
	}
	p.wholeWall = res.Wall
	for _, n := range names {
		p.infos = append(p.infos, testInfo{Name: n})
	}
	p.mod.coverAll(p.pkg.ImportPath, names)
	return "", nil
}

func (m *modRun) coverAll(pkg string, names []string) {
	for _, o := range m.pkgs {
		for i := range o.covering {
			for _, n := range names {
				o.covering[i] = append(o.covering[i], testID{Pkg: pkg, Name: n})
			}
		}
	}
}

type coverOutcome struct {
	info    testInfo
	covered map[int]bool
	blocks  []int
	reaches bool
	err     error
	flaky   bool
	blind   bool
	nondet  bool
}

func (o coverOutcome) needsSolo() bool {
	return o.info.Failed || o.flaky || o.nondet || o.blind
}

func (p *pkgRun) baselineCover(ctx context.Context) (string, error) {
	names, err := p.listTests(ctx, p.coverBinary())
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "no tests", nil
	}
	outcomes := make([]coverOutcome, len(names))
	if wall, ok := p.touchesNoSite(ctx); ok {
		for i, n := range names {
			outcomes[i] = coverOutcome{info: testInfo{Name: n, Wall: wall / time.Duration(len(names))}}
		}
	} else {
		workers := min(p.opts.Jobs, cpuCount())
		parallel(workers, len(names), func(i int) {
			outcomes[i] = p.coverOne(ctx, i, names[i])
		})
		if workers > 1 {
			for i := range outcomes {
				if outcomes[i].err == nil && outcomes[i].needsSolo() {
					outcomes[i] = p.coverOne(ctx, i, names[i])
				}
			}
		}
	}
	passing := 0
	for _, o := range outcomes {
		if o.err != nil {
			return "", o.err
		}
		p.infos = append(p.infos, o.info)
		if o.nondet {
			if p.nondet == nil {
				p.nondet = map[string]bool{}
			}
			p.nondet[o.info.Name] = true
		}
		if o.blind {
			p.blind = append(p.blind, testID{Pkg: p.pkg.ImportPath, Name: o.info.Name})
		}
		if o.flaky {
			p.result.Flaky++
			if p.flakyTests == nil {
				p.flakyTests = map[string]bool{}
			}
			p.flakyTests[o.info.Name] = true
		}
		vtracef(p.opts.Host, "baseline %s failed=%v flaky=%v blind=%v nondet=%v covered=%d wall=%s", o.info.Name, o.info.Failed, o.flaky, o.blind, o.nondet, len(o.covered), o.info.Wall)
		if !o.info.Failed {
			passing++
		}
	}
	if passing == 0 {
		return "every test fails at baseline", nil
	}
	p.blocks = map[string][]int{}
	p.reaching = map[string]bool{}
	for _, o := range outcomes {
		p.reaching[o.info.Name] = o.reaches
		id := testID{Pkg: p.pkg.ImportPath, Name: o.info.Name}
		p.blocks[o.info.Name] = o.blocks
		if o.info.Failed && p.opts.Verdict == VerdictVotes {
			continue
		}
		for sid := range o.covered {
			ref := p.mod.where[sid]
			ref.p.covering[ref.i] = append(ref.p.covering[ref.i], id)
		}
	}
	p.coverSuiteState(ctx, outcomes)
	return "", nil
}

func (p *pkgRun) anyUncovered() bool {
	for _, o := range p.mod.pkgs {
		for _, c := range o.covering {
			if len(c) == 0 {
				return true
			}
		}
	}
	return false
}

func (p *pkgRun) coverSuiteState(ctx context.Context, outcomes []coverOutcome) {
	if !p.anyUncovered() {
		return
	}
	for _, o := range outcomes {
		if o.info.Failed || o.flaky || o.blind {
			return
		}
	}
	profile := filepath.Join(p.tmp, "cover-suite.out")
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env), baselineTimeout, p.coverBinary(), "-test.count=1", "-test.coverprofile="+profile)
	if res.Err != nil || res.Failed || res.TimedOut {
		return
	}
	blocks, err := readProfile(profile)
	if err != nil {
		return
	}
	ids := make([]testID, len(outcomes))
	for i, o := range outcomes {
		ids[i] = testID{Pkg: p.pkg.ImportPath, Name: o.info.Name}
	}
	for sid := range p.coveredSites(blocks) {
		if ref := p.mod.where[sid]; len(ref.p.covering[ref.i]) == 0 {
			ref.p.covering[ref.i] = slices.Clone(ids)
		}
	}
}

func (p *pkgRun) touchesNoSite(ctx context.Context) (time.Duration, bool) {
	if p.mod.changes == nil || p.opts.Prune {
		return 0, false
	}
	profile := filepath.Join(p.tmp, "cover-all.out")
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env), baselineTimeout, p.coverBinary(), "-test.count=1", "-test.coverprofile="+profile)
	if res.Err != nil || res.Failed || res.TimedOut {
		return 0, false
	}
	blocks, err := p.readCover(profile)
	if err != nil {
		return 0, false
	}
	return res.Wall, len(p.coveredSites(blocks)) == 0
}

func (p *pkgRun) coverOne(ctx context.Context, i int, name string) coverOutcome {
	var twice coverOutcome
	out := p.coverRun(ctx, fmt.Sprint(i), name)
	if out.err == nil && !out.info.Failed {
		p.unionCover(ctx, &out, i, name, twice)
	}
	if out.err != nil || !out.info.Failed {
		return out
	}
	for k := 1; k <= flakyBaselineReruns; k++ {
		again := p.coverRun(ctx, fmt.Sprintf("%d-%d", i, k), name)
		if again.err != nil {
			return again
		}
		if !again.info.Failed {
			again.flaky = true
			return again
		}
	}
	out.flaky = true
	out.blind = len(out.covered) == 0
	return out
}

func (p *pkgRun) coverRun(ctx context.Context, tag, name string) coverOutcome {
	profile := filepath.Join(p.tmp, fmt.Sprintf("cover-%s.out", tag))
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env), baselineTimeout, p.coverBinary(),
		"-test.run", quoteNames([]string{name}), "-test.count=1", "-test.coverprofile="+profile)
	out := coverOutcome{info: testInfo{Name: name, Wall: res.Wall}}
	if res.Err != nil {
		out.err = res.Err
		return out
	}
	if res.Failed || res.TimedOut {
		out.info.Failed = true
		if res.Failed {
			if blocks, err := p.readCover(profile); err == nil {
				out.covered = p.coveredSites(blocks)
			}
		}
		return out
	}
	blocks, err := p.readCover(profile)
	if err != nil {
		out.err = err
		return out
	}
	out.covered = p.coveredSites(blocks)
	out.reaches = p.reachesPackage(blocks)
	if p.opts.Prune {
		out.blocks = p.mod.blockIDs(blocks)
	}
	return out
}

func (p *pkgRun) reachesPackage(blocks []block) bool {
	for _, b := range blocks {
		if b.Count > 0 && path.Dir(b.File) == p.pkg.ImportPath {
			return true
		}
	}
	return false
}

func (p *pkgRun) readCover(profile string) ([]block, error) {
	blocks, err := readProfile(profile)
	if err != nil || !p.opts.OneBuild {
		return blocks, err
	}
	return p.mod.originalBlocks(blocks), nil
}

func (m *modRun) originalBlocks(blocks []block) []block {
	out := make([]block, len(blocks))
	for i, b := range blocks {
		if pm := m.posMaps[b.File]; pm != nil {
			b.StartLine, b.StartCol = pm.Original(b.StartLine, b.StartCol)
			b.EndLine, b.EndCol = pm.Original(b.EndLine, b.EndCol)
		}
		out[i] = b
	}
	return out
}

func (m *modRun) buildArgs() []string {
	if m.opts.OneBuild && m.opts.Selection == "cover" {
		return m.opts.tagArgs("-overlay", m.overlay, "-cover", "-covermode=set", "-coverpkg="+m.coverpkg)
	}
	return m.opts.tagArgs("-overlay", m.overlay)
}

func readProfile(profile string) ([]block, error) {
	f, err := os.Open(profile)
	if err != nil {
		return nil, fmt.Errorf("coverage profile: %w", err)
	}
	defer f.Close()
	return parseProfile(f)
}

func (m *modRun) blockIDs(blocks []block) []int {
	var keys []blockKey
	for _, b := range blocks {
		if b.Count > 0 {
			keys = append(keys, blockKey{b.File, b.StartLine, b.StartCol, b.EndLine, b.EndCol})
		}
	}
	return m.blockIdx.intern(keys)
}

func (p *pkgRun) coveredSites(blocks []block) map[int]bool {
	covered := map[int]bool{}
	inside := map[int]bool{}
	for _, b := range blocks {
		if b.Count > 0 {
			p.coverFunctions(b, covered)
		}
		p.coverExpressions(b, covered, inside)
	}
	p.coverStranded(blocks, covered, inside)
	p.coverExecutedLines(blocks, covered)
	return covered
}

func (p *pkgRun) coverExecutedLines(blocks []block, covered map[int]bool) {
	executed := map[string]map[int]bool{}
	for _, b := range blocks {
		if b.Count == 0 {
			continue
		}
		if executed[b.File] == nil {
			executed[b.File] = map[int]bool{}
		}
		for line := b.StartLine; line <= b.EndLine; line++ {
			executed[b.File][line] = true
		}
	}
	for file, lines := range executed {
		for _, id := range p.mod.byPos[file] {
			if lines[p.siteOf(id).At] {
				covered[id] = true
			}
		}
	}
}

func (p *pkgRun) coverFunctions(b block, covered map[int]bool) {
	for _, id := range p.mod.byFile[b.File] {
		if s := p.siteOf(id); b.StartLine >= s.Line && b.EndLine <= s.EndLine {
			covered[id] = true
		}
	}
}

func (p *pkgRun) siteOf(id int) site {
	ref := p.mod.where[id]
	return ref.p.sites[ref.i]
}

func before(line, col, toLine, toCol int) bool {
	return line < toLine || line == toLine && col < toCol
}

func (p *pkgRun) coverExpressions(b block, covered, inside map[int]bool) {
	ids := p.mod.byPos[b.File]
	first := sort.Search(len(ids), func(i int) bool {
		s := p.siteOf(ids[i])
		return !before(s.At, s.Col, b.StartLine, b.StartCol)
	})
	for _, id := range ids[first:] {
		s := p.siteOf(id)
		if !before(s.At, s.Col, b.EndLine, b.EndCol) {
			return
		}
		inside[id] = true
		if b.Count > 0 {
			covered[id] = true
		}
	}
}

func (p *pkgRun) coverStranded(blocks []block, covered, inside map[int]bool) {
	files := map[string]bool{}
	for _, b := range blocks {
		files[b.File] = true
	}
	for file := range files {
		for _, id := range p.mod.byPos[file] {
			if !inside[id] {
				p.coverByFunction(file, id, blocks, covered)
			}
		}
	}
}

func (p *pkgRun) coverByFunction(file string, id int, blocks []block, covered map[int]bool) {
	s := p.siteOf(id)
	for _, b := range blocks {
		if b.Count > 0 && b.File == file && b.StartLine >= s.Line && b.EndLine <= s.EndLine {
			covered[id] = true
			return
		}
	}
}

func sortedKeys(set map[string]bool) []string {
	var keys []string
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func mergeBlocks(a, b []int) []int {
	if len(b) == 0 {
		return a
	}
	merged := append(slices.Clone(a), b...)
	slices.Sort(merged)
	return slices.Compact(merged)
}

func (p *pkgRun) unionCover(ctx context.Context, out *coverOutcome, i int, name string, early coverOutcome) {
	again := early
	if early.info.Name == "" {
		again = p.coverRun(ctx, fmt.Sprintf("%d-twice", i), name)
	}
	if again.err != nil || again.info.Failed {
		out.nondet = true
		return
	}
	first := maps.Clone(out.covered)
	out.nondet = !maps.Equal(first, again.covered)
	mergeCover(out, again)
	if !out.nondet && !p.mod.riskGraph().test(testID{Pkg: p.pkg.ImportPath, Name: name}) {
		return
	}
	third := p.coverRun(ctx, fmt.Sprintf("%d-thrice", i), name)
	if third.err != nil || third.info.Failed {
		out.nondet = true
		return
	}
	out.nondet = out.nondet || !maps.Equal(first, third.covered)
	mergeCover(out, third)
	for k := 0; k < extraRandomCoverRuns && !out.nondet && out.info.Wall < randomCoverWallCap && p.mod.riskGraph().randomTest(testID{Pkg: p.pkg.ImportPath, Name: name}); k++ {
		more := p.coverRun(ctx, fmt.Sprintf("%d-more%d", i, k), name)
		if more.err != nil || more.info.Failed {
			out.nondet = true
			return
		}
		out.nondet = !maps.Equal(first, more.covered)
		mergeCover(out, more)
	}
}

const (
	extraRandomCoverRuns = 5
	randomCoverWallCap   = time.Second
)

func mergeCover(out *coverOutcome, more coverOutcome) {
	if out.covered == nil {
		out.covered = map[int]bool{}
	}
	maps.Copy(out.covered, more.covered)
	out.blocks = mergeBlocks(out.blocks, more.blocks)
}
