package prof

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const (
	significance     = 0.05
	minCoverage      = 0.03
	defaultTargets   = 3
	defaultCausalRun = 6
	defaultProfiles  = 5
	maxProfiles      = 9
	moreRunsSpread   = 0.3
	defaultSpeedup   = 0.5
	picosPerNano     = 1000
	wallProbes       = 3
	maxRounds        = 4
	settleFraction   = 0.15
)

// CausalOptions adds the virtual speedup experiment to ProbeOptions.
// CPUTime measures process CPU time and spins delays on the thread CPU clock, so machine load does not move the result; it is for CPU-bound code.
type CausalOptions struct {
	ProbeOptions
	Targets  int
	Speedup  float64
	CPUTime  bool
	Profiles int
	Expect   []Expectation
}

// Effect is the predicted end-to-end gain if one function ran Speedup faster, with its coverage and realization.
// Realization far from 1 means the delays overlapped with waiting and the gain is not significant.
type Effect struct {
	Func        string  `json:"func"`
	File        string  `json:"file"`
	Line        int     `json:"line"`
	SharePct    float64 `json:"cpu_share_pct"`
	Coverage    float64 `json:"coverage"`
	Realization float64 `json:"realization"`
	CtrlMS      float64 `json:"control_ms"`
	ScaledMS    float64 `json:"scaled_ms"`
	GainPct     float64 `json:"predicted_gain_pct"`
	P           float64 `json:"p"`
	Significant bool    `json:"significant"`
	Method      string  `json:"method"`
	AmdahlPct   float64 `json:"amdahl_gain_pct"`
	GCSharePct  float64 `json:"gc_share_pct"`
	AllocPct    float64 `json:"alloc_share_pct"`
	CumSharePct float64 `json:"cum_share_pct"`
	CumAmdahl   float64 `json:"cum_amdahl_gain_pct"`

	ExpectedSpeedup float64 `json:"expected_speedup,omitempty"`
	RemovedAlloc    float64 `json:"removed_alloc_frac,omitempty"`
	SpreadPct       float64 `json:"spread_pct"`
	Unstable        bool    `json:"unstable"`
}

const (
	methodVirtual      = "virtual"
	methodAmdahl       = "amdahl"
	minTrustedCoverage = 0.4
	minRealization     = 0.6
	maxRealization     = 1.6
)

// CausalNote is carried by every causal result: the gains rank targets and are not a size to promise.
const CausalNote = "ranking only: predicted gains order the targets, they do not promise a magnitude"

// CausalResult is the ranked effects of one package.
type CausalResult struct {
	Note    string   `json:"note"`
	Package string   `json:"package"`
	Speedup float64  `json:"speedup"`
	Runs    int      `json:"runs"`
	CPUWall float64  `json:"cpu_wall"`
	Effects []Effect `json:"effects"`

	Unmatched []string `json:"unmatched_expectations,omitempty"`
}

var (
	genericArgs = regexp.MustCompile(`\[[^\[\]]*\]`)
	closureTail = regexp.MustCompile(`(\.func\d+|\.gowrap\d+|\.\d+)+$`)
)

func normalizeName(n string) string {
	n = genericArgs.ReplaceAllString(n, "")
	return closureTail.ReplaceAllString(n, "")
}

type owners struct {
	owned map[string]int64
	cum   map[string]int64
	total int64
	gc    int64
}

func backgroundGC(s Sample, t tables) bool {
	for _, lid := range s.LocationIDs {
		loc := t.locs[lid]
		if loc == nil {
			continue
		}
		for _, ln := range loc.Lines {
			if f := t.funcs[ln.FuncID]; f != nil {
				switch f.Name {
				case "runtime.gcBgMarkWorker", "runtime.bgsweep", "runtime.bgscavenge":
					return true
				}
			}
		}
	}
	return false
}

func ownedAllocs(p *Profile, probed map[string]bool) owners {
	col := p.TypeIndex("alloc_space")
	o := owners{owned: map[string]int64{}}
	if col < 0 {
		return o
	}
	t := p.tables()
	for _, s := range p.Samples {
		if col >= len(s.Values) {
			continue
		}
		o.total += s.Values[col]
		if name := firstProbed(s, t, probed); name != "" {
			o.owned[name] += s.Values[col]
		}
	}
	return o
}

func ownedTimes(p *Profile, probed map[string]bool) owners {
	col := p.TypeIndex("cpu")
	o := owners{owned: map[string]int64{}, cum: map[string]int64{}}
	if col < 0 {
		return o
	}
	t := p.tables()
	for _, s := range p.Samples {
		if col >= len(s.Values) {
			continue
		}
		o.total += s.Values[col]
		for name := range onStack(s, t, probed) {
			o.cum[name] += s.Values[col]
		}
		if name := firstProbed(s, t, probed); name != "" {
			o.owned[name] += s.Values[col]
		} else if backgroundGC(s, t) {
			o.gc += s.Values[col]
		}
	}
	return o
}

func onStack(s Sample, t tables, probed map[string]bool) map[string]bool {
	seen := map[string]bool{}
	for _, lid := range s.LocationIDs {
		loc := t.locs[lid]
		if loc == nil {
			continue
		}
		for _, ln := range loc.Lines {
			if f := t.funcs[ln.FuncID]; f != nil {
				if n := normalizeName(f.Name); probed[n] {
					seen[n] = true
				}
			}
		}
	}
	return seen
}

func firstProbed(s Sample, t tables, probed map[string]bool) string {
	for _, lid := range s.LocationIDs {
		loc := t.locs[lid]
		if loc == nil {
			continue
		}
		for _, ln := range loc.Lines {
			if f := t.funcs[ln.FuncID]; f != nil {
				if n := normalizeName(f.Name); probed[n] {
					return n
				}
			}
		}
	}
	return ""
}

type causalRun struct {
	o         CausalOptions
	pkgDir    string
	dir       string
	probedBin string
	inst      *Instrumented
	calls     map[string]int64
	own       owners
	alloc     owners
	runs      []runStat
	wallNS    float64
	ctrlTable string
	ctrlWall  []float64
	ctrlCPU   []float64
}

// Causal predicts, for the busiest functions, the end-to-end gain of making each one faster.
// Every other probed function is slowed by its profile share and the slowed wall is rescaled against a control run.
func Causal(ctx context.Context, o CausalOptions) ([]CausalResult, error) {
	o.Options = o.withDefaults()
	if o.Runs < 4 {
		o.Runs = defaultCausalRun
	}
	if o.Targets <= 0 {
		o.Targets = defaultTargets
	}
	if o.Profiles < 1 {
		o.Profiles = defaultProfiles
	}
	if o.Speedup <= 0 || o.Speedup >= 1 {
		o.Speedup = defaultSpeedup
	}
	only, err := compileOnly(o.Only)
	if err != nil {
		return nil, err
	}
	pkgs, err := testedPackages(ctx, o.Options)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "vxprof-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	var out []CausalResult
	for i, pkg := range pkgs {
		pdir := filepath.Join(dir, strconv.Itoa(i))
		inst, err := Instrument(pkg, only, nil, o.Exact, pdir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pkg.ImportPath, err)
		}
		r := &causalRun{o: o, pkgDir: pkg.Dir, dir: pdir, inst: inst}
		res, err := r.run(ctx, pkg.ImportPath)
		if err != nil {
			return nil, err
		}
		out = append(out, *res)
	}
	return out, nil
}

func (r *causalRun) run(ctx context.Context, importPath string) (*CausalResult, error) {
	plain := filepath.Join(r.dir, "plain.bin")
	r.probedBin = filepath.Join(r.dir, "probed.bin")
	if err := engine.BuildTest(ctx, r.o.Root, importPath, r.o.Tags, "", plain); err != nil {
		return nil, err
	}
	if err := engine.BuildTest(ctx, r.o.Root, importPath, r.o.Tags, r.inst.Overlay, r.probedBin); err != nil {
		return nil, err
	}
	if err := r.learn(ctx, plain); err != nil {
		return nil, err
	}
	targets := r.expectTargets(r.targets())
	if len(targets) == 0 {
		return nil, fmt.Errorf("%s: no probed function owns CPU samples; raise -repeat", importPath)
	}
	return r.experiment(ctx, importPath, targets)
}

func (r *causalRun) learn(ctx context.Context, plain string) error {
	probed := map[string]bool{}
	for _, f := range r.inst.Funcs {
		probed[normalizeName(f.Name)] = true
	}
	for i := 0; i < maxProfiles; i++ {
		if i >= r.o.Profiles && !r.needsMoreProfiles() {
			break
		}
		cpuPath := filepath.Join(r.dir, fmt.Sprintf("plain%d.cpu", i))
		if _, err := Exec(ctx, RunSpec{Binary: plain, Dir: r.pkgDir, Run: r.o.Run, Count: r.o.Repeat, CPU: cpuPath, Timeout: r.o.Timeout}); err != nil {
			return err
		}
		prof, err := readProfile(cpuPath)
		if err != nil {
			return err
		}
		st := runStat{own: ownedTimes(prof, probed)}
		memPath := filepath.Join(r.dir, fmt.Sprintf("plain%d.mem", i))
		if _, err := Exec(ctx, RunSpec{Binary: plain, Dir: r.pkgDir, Run: r.o.Run, Count: r.o.Repeat, Mem: memPath, MemRate: defaultMemRate, Timeout: r.o.Timeout}); err == nil {
			if mem, err := readProfile(memPath); err == nil {
				st.alloc = ownedAllocs(mem, probed)
			}
		}
		r.runs = append(r.runs, st)
	}
	r.own, r.alloc = pooled(r.runs)
	countsPath := filepath.Join(r.dir, "counts0.txt")
	if err := r.writeControlTable(); err != nil {
		return err
	}
	walls := make([]float64, 0, wallProbes)
	for range wallProbes {
		res, err := Exec(ctx, RunSpec{Binary: r.probedBin, Dir: r.pkgDir, Run: r.o.Run, Count: r.o.Repeat, Timeout: r.o.Timeout, Env: r.env("VXPROF_OUT="+countsPath, "VXPROF_DELAYS="+r.ctrlTable)})
		if err != nil {
			return err
		}
		walls = append(walls, float64(r.cost(res).Nanoseconds()))
	}
	r.wallNS = stats.Median(walls)
	fps, err := readCounts(countsPath, r.inst.Funcs)
	if err != nil {
		return err
	}
	r.calls = map[string]int64{}
	for _, f := range fps {
		r.calls[normalizeName(f.Name)] += f.Calls
	}
	return nil
}

func cpuWallRatio(cpu, wall []float64) float64 {
	if len(cpu) == 0 || len(wall) == 0 {
		return 0
	}
	return stats.Median(cpu) / stats.Median(wall)
}

func (r *causalRun) cost(res RunResult) time.Duration {
	if r.o.CPUTime {
		return res.CPU
	}
	return res.Wall
}

func (r *causalRun) env(vars ...string) []string {
	if r.o.CPUTime {
		return append(vars, "VXPROF_CPUDELAY=1")
	}
	return vars
}

func (r *causalRun) writeControlTable() error {
	var b strings.Builder
	for _, f := range r.inst.Funcs {
		fmt.Fprintf(&b, "%d 1\n", f.ID)
	}
	r.ctrlTable = filepath.Join(r.dir, "delays-control.txt")
	return os.WriteFile(r.ctrlTable, []byte(b.String()), 0o600)
}

func (r *causalRun) targets() []string {
	var names []string
	for n, v := range r.own.owned {
		if v > 0 && r.calls[n] > 0 {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(r.own.owned[b], r.own.owned[a]), strings.Compare(a, b))
	})
	return names[:min(len(names), r.o.Targets)]
}

type plan struct {
	target   string
	table    string
	coverage float64
	k        float64
	extraMS  float64
}

type delay struct {
	id    int
	perNS float64
}

func delayTable(own owners, calls map[string]int64, funcs []FuncInfo, target string, k, wallNS float64) ([]delay, float64, float64) {
	nonTarget := max(wallNS, float64(own.total)) - float64(own.owned[target])
	if nonTarget <= 0 {
		return nil, 0, 0
	}
	var covered float64
	for n, v := range own.owned {
		if n != target && calls[n] > 0 {
			covered += float64(v)
		}
	}
	coverage := covered / nonTarget
	if coverage < minCoverage {
		return nil, coverage, 0
	}
	extra := (k - 1) * nonTarget
	var out []delay
	for _, f := range funcs {
		n := normalizeName(f.Name)
		if n == target || calls[n] == 0 || own.owned[n] == 0 {
			continue
		}
		out = append(out, delay{f.ID, extra * float64(own.owned[n]) / covered / float64(calls[n])})
	}
	return out, coverage, extra
}

func (r *causalRun) plan(target string, idx int) plan {
	p := plan{target: target, k: 1 / (1 - r.o.Speedup)}
	delays, coverage, extra := delayTable(r.own, r.calls, r.inst.Funcs, target, p.k, r.wallNS)
	p.coverage = coverage
	p.extraMS = extra / 1e6 / max(1, float64(r.own.total)/r.wallNS)
	if len(delays) == 0 {
		return p
	}
	var b strings.Builder
	for _, d := range delays {
		fmt.Fprintf(&b, "%d %d\n", d.id, int64(math.Round(d.perNS*picosPerNano)))
	}
	p.table = filepath.Join(r.dir, fmt.Sprintf("delays%d.txt", idx))
	if err := os.WriteFile(p.table, []byte(b.String()), 0o600); err != nil {
		p.table = ""
	}
	return p
}

func (r *causalRun) experiment(ctx context.Context, importPath string, targets []string) (*CausalResult, error) {
	plans := make([]plan, len(targets))
	for i, t := range targets {
		plans[i] = r.plan(t, i)
	}
	ctrl := []float64{}
	exp := make([][]float64, len(plans))
	for round := 0; round < maxRounds; round++ {
		if round > 0 && r.settled(plans, ctrl, exp) {
			break
		}
		if err := r.measure(ctx, plans, &ctrl, exp); err != nil {
			return nil, err
		}
	}
	res := &CausalResult{Note: CausalNote, Package: importPath, Speedup: r.o.Speedup, Runs: len(ctrl), CPUWall: cpuWallRatio(r.ctrlCPU, r.ctrlWall)}
	for i, p := range plans {
		res.Effects = append(res.Effects, r.effect(p, ctrl, exp[i]))
	}
	res.Unmatched = r.applyExpectations(res.Effects)
	rankEffects(res.Effects)
	return res, nil
}

func (r *causalRun) measure(ctx context.Context, plans []plan, ctrl *[]float64, exp [][]float64) error {
	for range r.o.Runs {
		c, err := Exec(ctx, RunSpec{Binary: r.probedBin, Dir: r.pkgDir, Run: r.o.Run, Count: r.o.Repeat, Timeout: r.o.Timeout, Env: r.env("VXPROF_DELAYS=" + r.ctrlTable)})
		if err != nil {
			return err
		}
		*ctrl = append(*ctrl, ms(r.cost(c)))
		r.ctrlWall, r.ctrlCPU = append(r.ctrlWall, ms(c.Wall)), append(r.ctrlCPU, ms(c.CPU))
		for i, p := range plans {
			if p.table == "" {
				continue
			}
			e, err := Exec(ctx, RunSpec{Binary: r.probedBin, Dir: r.pkgDir, Run: r.o.Run, Count: r.o.Repeat, Timeout: r.o.Timeout, Env: r.env("VXPROF_DELAYS=" + p.table)})
			if err != nil {
				return err
			}
			exp[i] = append(exp[i], ms(r.cost(e)))
		}
	}
	return nil
}

func (r *causalRun) settled(plans []plan, ctrl []float64, exp [][]float64) bool {
	for i, p := range plans {
		if p.table == "" || p.extraMS <= 0 {
			continue
		}
		if medianSE(pairedDiffs(ctrl, exp[i])) > settleFraction*p.extraMS {
			return false
		}
	}
	return true
}

func pairedDiffs(ctrl, exp []float64) []float64 {
	n := min(len(ctrl), len(exp))
	d := make([]float64, n)
	for i := range n {
		d[i] = exp[i] - ctrl[i]
	}
	return d
}

func medianSE(d []float64) float64 {
	if len(d) < 3 {
		return math.Inf(1)
	}
	m := stats.Median(d)
	dev := make([]float64, len(d))
	for i, v := range d {
		dev[i] = math.Abs(v - m)
	}
	return 1.2533 * 1.4826 * stats.Median(dev) / math.Sqrt(float64(len(d)))
}

func (r *causalRun) effect(p plan, ctrl, exp []float64) Effect {
	e := Effect{Func: p.target, Coverage: p.coverage, P: 1, Method: methodAmdahl}
	for _, f := range r.inst.Funcs {
		if normalizeName(f.Name) == p.target {
			e.File, e.Line = f.File, f.Line
			break
		}
	}
	own, cum, gc, alloc := r.series(p.target)
	share, cumShare, gcShare, allocShare := stats.Median(own), stats.Median(cum), stats.Median(gc), stats.Median(alloc)
	e.SharePct, e.CumSharePct, e.GCSharePct, e.AllocPct = 100*share, 100*cumShare, 100*gcShare, 100*allocShare
	gcTerm := gcShare * allocShare
	e.AmdahlPct = 100 * (share + gcTerm) * r.o.Speedup
	e.CumAmdahl = 100 * (cumShare + gcTerm) * r.o.Speedup
	gains := make([]float64, len(cum))
	for i := range cum {
		gains[i] = 100 * (cum[i] + gc[i]*alloc[i]) * r.o.Speedup
	}
	e.SpreadPct = halfRange(gains)
	e.Unstable = e.SpreadPct > e.CumAmdahl
	e.GainPct = e.AmdahlPct
	if p.table == "" || len(exp) == 0 {
		return e
	}
	e.CtrlMS = stats.Median(ctrl)
	realized := stats.Median(pairedDiffs(ctrl, exp))
	if p.extraMS > 0 {
		e.Realization = realized / p.extraMS
	}
	nonTargetMS := p.extraMS / (p.k - 1)
	kEff := 1 + realized/nonTargetMS
	if nonTargetMS <= 0 || kEff <= 1 {
		return e
	}
	scaled := make([]float64, len(exp))
	for i, v := range exp {
		scaled[i] = v / kEff
	}
	e.ScaledMS = stats.Median(scaled)
	effective := 1 - 1/kEff
	virtual := 100 * (1 - e.ScaledMS/e.CtrlMS) * r.o.Speedup / effective
	e.P = stats.MannWhitneyP(ctrl, scaled)
	if p.coverage < minTrustedCoverage || e.Realization < minRealization || e.Realization > maxRealization {
		return e
	}
	e.Method, e.GainPct = methodVirtual, virtual
	e.Significant = e.P < significance && e.GainPct > 0
	return e
}

func rankEffects(es []Effect) {
	slices.SortFunc(es, func(a, b Effect) int {
		if a.Unstable != b.Unstable {
			if b.Unstable {
				return -1
			}
			return 1
		}
		if a.Significant != b.Significant {
			if a.Significant {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.GainPct, a.GainPct), strings.Compare(a.Func, b.Func))
	})
}
