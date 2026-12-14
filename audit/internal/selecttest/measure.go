package selecttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/procgroup"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/runhistory"
)

// MeasureOptions configures a measurement of selection savings over the recent history of a repository.
type MeasureOptions struct {
	Commits  int
	Runs     int
	MapEvery int
	Prune    string
	Patterns []string
	Configs  []Levers
	Timed    Levers
	Log      io.Writer
	Progress func(Measurement)
	CI       CIRunner
	CIForced CIRunner
	OnlyCI   bool
}

// CIOutcome is one run of a CI pass: its wall and every package or test it reported failed (Name is empty for a package).
type CIOutcome struct {
	MS     int64
	Failed []FailedTest
	Stage  CIStage
}

// CIStage is where the wall of one CI pass went: the plan mode and the ms of each stage; vet runs beside build and run.
type CIStage struct {
	Mode    string `json:"mode"`
	PlanMS  int64  `json:"plan_ms"`
	BuildMS int64  `json:"build_ms"`
	KeyMS   int64  `json:"key_ms,omitempty"`
	RunMS   int64  `json:"run_ms"`
	VetMS   int64  `json:"vet_ms"`
}

// FailedTest names a failed test, or a failed package when Name is empty.
type FailedTest struct {
	Package string
	Name    string
}

// CIRunner runs one CI pass over the module in dir, with GOCACHE=cache when cache is set, planning from the map at mapPath against base.
type CIRunner func(ctx context.Context, dir, cache, mapPath, base string) CIOutcome

// ConfigResult is the selection of one lever set for one commit and its safety against the measured outcomes.
type ConfigResult struct {
	Levers   string   `json:"levers"`
	Selected int      `json:"selected"`
	Total    int      `json:"total"`
	Packages int      `json:"packages"`
	SelectMS int64    `json:"select_ms"`
	Fallback string   `json:"fallback,omitempty"`
	Misses   []string `json:"misses,omitempty"`
}

// CommitResult is everything measured for one commit: selections, safety and the wall of each way of running the suite.
type CommitResult struct {
	SHA               string         `json:"sha"`
	Subject           string         `json:"subject"`
	Skipped           string         `json:"skipped,omitempty"`
	MapBase           string         `json:"map_base"`
	Diff              int            `json:"changed_outcomes"`
	ChangedTests      []string       `json:"changed_tests,omitempty"`
	Flaky             int            `json:"flaky_excluded"`
	Configs           []ConfigResult `json:"configs"`
	FullMS            []int64        `json:"full_ms"`
	PkgMS             []int64        `json:"package_level_ms"`
	RunMS             []int64        `json:"test_level_ms"`
	PruneMS           []int64        `json:"pruned_ms,omitempty"`
	PolicyMS          []int64        `json:"policy_ms"`
	PolicyMode        []string       `json:"policy_mode"`
	Calibration       float64        `json:"calibration"`
	SavingCalibration float64        `json:"saving_calibration"`
	PredFullMS        int64          `json:"predicted_full_ms"`
	PredSelMS         int64          `json:"predicted_selected_ms"`
	FullTestMS        []int64        `json:"full_package_elapsed_ms"`
	RunTestMS         []int64        `json:"test_level_package_elapsed_ms"`
	PruneMisses       []string       `json:"prune_misses,omitempty"`
	RunMisses         []string       `json:"run_misses,omitempty"`
	CIMS              []int64        `json:"ci_ms,omitempty"`
	CIStages          []CIStage      `json:"ci_stages,omitempty"`
	CIMisses          []string       `json:"ci_misses,omitempty"`
	CIExtra           []string       `json:"ci_extra_failures,omitempty"`
	CIUnseen          []string       `json:"ci_unseen_failures,omitempty"`
	ForcedMS          []int64        `json:"forced_ms,omitempty"`
	ForcedStages      []CIStage      `json:"forced_stages,omitempty"`
	ForcedMisses      []string       `json:"forced_misses,omitempty"`
	ForcedUnseen      []string       `json:"forced_unseen_failures,omitempty"`
	ForcedExtra       []string       `json:"forced_extra_failures,omitempty"`
	RunExtra          []string       `json:"run_extra_failures,omitempty"`
}

// Measurement is the result of Measure.
type Measurement struct {
	Commits []CommitResult `json:"commits"`
}

type testKeyed struct {
	Package string
	Name    string
}

type runOutcome struct {
	failed  map[testKeyed]bool
	present map[testKeyed]bool
	elapsed float64
}

type goTestEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
}

type timedRun struct {
	ms    int64
	out   runOutcome
	stage CIStage
}

func parseRun(out []byte) runOutcome {
	o := runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var ev goTestEvent
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil || strings.Contains(ev.Test, "/") {
			continue
		}
		k := testKeyed{ev.Package, ev.Test}
		if ev.Test == "" && ev.Package != "" && (ev.Action == "pass" || ev.Action == "fail") {
			o.elapsed += ev.Elapsed
		}
		switch ev.Action {
		case "fail":
			o.failed[k] = true
			o.present[k] = true
		case "pass", "skip":
			o.present[k] = true
		}
	}
	return o
}

func goTest(ctx context.Context, dir, cache string, args ...string) timedRun {
	cmd := exec.CommandContext(ctx, "go", append([]string{"test", "-count=1", "-json", "-timeout=15m"}, args...)...)
	cmd.Dir = dir
	procgroup.Isolate(cmd)
	if cache != "" {
		cmd.Env = append(os.Environ(), "GOCACHE="+cache)
	}
	start := time.Now()
	out, _ := cmd.Output()
	return timedRun{ms: time.Since(start).Milliseconds(), out: parseRun(out)}
}

func commitList(ctx context.Context, top string, n int) ([][3]string, error) {
	out, err := run(ctx, top, "git", "log", "--no-merges", "-n", fmt.Sprint(n), "--format=%H%x1f%P%x1f%s", "--", "*.go")
	if err != nil {
		return nil, err
	}
	var list [][3]string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(line, "\x1f", 3)
		if len(f) == 3 && f[1] != "" {
			list = append(list, [3]string{f[0], strings.Fields(f[1])[0], f[2]})
		}
	}
	slices.Reverse(list)
	return list, nil
}

type worktree struct {
	top  string
	path string
	mod  string
}

func addTree(ctx context.Context, top, prefix, tmp, name, sha string) (worktree, error) {
	path := filepath.Join(tmp, name)
	if _, err := run(ctx, top, "git", "worktree", "add", "--detach", "-f", path, sha); err != nil {
		return worktree{}, err
	}
	return worktree{top: top, path: path, mod: filepath.Join(path, prefix)}, nil
}

func (w worktree) remove(ctx context.Context) {
	_, _ = run(ctx, w.top, "git", "worktree", "remove", "--force", w.path)
	_ = os.RemoveAll(w.path)
}

func repoPrefix(ctx context.Context, dir string) (string, string, error) {
	top, err := run(ctx, dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	prefix, err := run(ctx, dir, "git", "rev-parse", "--show-prefix")
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(string(top)), strings.Trim(strings.TrimSpace(string(prefix)), "/"), nil
}

// Measure selects tests for each of the last opts.Commits Go commits of the repository at dir, runs the full and the selected suites, and checks the selection against the outcomes.
func Measure(ctx context.Context, dir string, opts MeasureOptions) (Measurement, error) {
	top, prefix, err := repoPrefix(ctx, dir)
	if err != nil {
		return Measurement{}, err
	}
	commits, err := commitList(ctx, top, opts.Commits)
	if err != nil {
		return Measurement{}, err
	}
	removed, err := loadRemoved(opts.Prune)
	if err != nil {
		return Measurement{}, err
	}
	tmp, err := os.MkdirTemp("", "vxaudit-measure-")
	if err != nil {
		return Measurement{}, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	m := &measurer{opts: opts, top: top, prefix: prefix, tmp: tmp, removed: removed}
	var out Measurement
	for i, c := range commits {
		var res CommitResult
		if err := m.commit(ctx, &res, i, c); err != nil {
			res.Skipped = err.Error()
		}
		fmt.Fprintf(opts.Log, "commit %d/%d %s: %s\n", i+1, len(commits), c[0][:10], summaryLine(res))
		out.Commits = append(out.Commits, res)
		if opts.Progress != nil {
			opts.Progress(out)
		}
	}
	return out, nil
}

func summaryLine(r CommitResult) string {
	if r.Skipped != "" {
		return "skipped: " + r.Skipped
	}
	last := r.Configs[len(r.Configs)-1]
	return fmt.Sprintf("selected %d/%d, full %v ms, test-level %v ms, misses %d", last.Selected, last.Total, r.FullMS, r.RunMS, len(last.Misses))
}

type measurer struct {
	opts    MeasureOptions
	top     string
	prefix  string
	tmp     string
	removed map[testKeyed]bool
	current Map
	hist    runhistory.Store
}

func (m *measurer) commit(ctx context.Context, res *CommitResult, i int, c [3]string) error {
	res.SHA, res.Subject = c[0], c[2]
	parent, err := addTree(ctx, m.top, m.prefix, m.tmp, "parent", c[1])
	if err != nil {
		return err
	}
	defer parent.remove(ctx)
	cur, err := addTree(ctx, m.top, m.prefix, m.tmp, "commit", c[0])
	if err != nil {
		return err
	}
	defer cur.remove(ctx)
	if i%max(m.opts.MapEvery, 1) == 0 || m.current.Base == "" {
		rec, err := Record(ctx, parent.mod, m.opts.Patterns)
		if err != nil && m.current.Base == "" {
			return fmt.Errorf("record map: %w", err)
		}
		if err == nil {
			m.current = rec
		}
	}
	res.MapBase = m.current.Base
	goTest(ctx, parent.mod, "", append([]string{"-run", "^$"}, m.opts.Patterns...)...)
	before := []timedRun{goTest(ctx, parent.mod, "", m.opts.Patterns...), goTest(ctx, parent.mod, "", m.opts.Patterns...)}
	mapPath, err := m.writeMap()
	if err != nil {
		return err
	}
	if m.opts.CI != nil {
		m.opts.CI(ctx, parent.mod, "", mapPath, "")
	}
	snap, err := m.snapshot(ctx)
	if err != nil {
		return err
	}
	defer os.RemoveAll(snap)
	selections := m.selections(ctx, cur.mod, res)
	timed := selections[len(selections)-1]
	var fulls, pkgs, runs, pruned, policy, cis, forced []timedRun
	var modes []string
	for r := 0; r < max(m.opts.Runs, 1); r++ {
		runFull := func() {
			fulls = append(fulls, m.cold(ctx, snap, func(cache string) timedRun { return goTest(ctx, cur.mod, cache, m.opts.Patterns...) }))
		}
		runCI := func() {
			if m.opts.CI != nil {
				cis = append(cis, m.cold(ctx, snap, func(cache string) timedRun { return m.ciRun(ctx, cur.mod, cache, mapPath) }))
			}
		}
		runForced := func() {
			if m.opts.CIForced != nil {
				forced = append(forced, m.cold(ctx, snap, func(cache string) timedRun { return m.ciRunWith(ctx, m.opts.CIForced, cur.mod, cache, mapPath) }))
			}
		}
		for _, step := range order(m.opts.CI != nil && m.opts.OnlyCI, runFull, runCI) {
			step()
		}
		runForced()
		if m.opts.OnlyCI {
			continue
		}
		pol, mode := m.cold2(ctx, snap, func(cache string) (timedRun, string) { return m.policy(ctx, cur.mod, cache) })
		policy, modes = append(policy, pol), append(modes, mode)
		pkgs = append(pkgs, m.cold(ctx, snap, func(cache string) timedRun { return m.runSelection(ctx, cur.mod, cache, timed, "package", nil) }))
		runs = append(runs, m.cold(ctx, snap, func(cache string) timedRun { return m.runSelection(ctx, cur.mod, cache, timed, "test", nil) }))
		if m.removed != nil {
			pruned = append(pruned, m.cold(ctx, snap, func(cache string) timedRun { return m.runSelection(ctx, cur.mod, cache, timed, "test", m.removed) }))
		}
	}
	diff, flaky := changedOutcomes(before, fulls)
	res.Diff, res.Flaky = len(diff), flaky
	res.ChangedTests = sortedKeyNames(diff)
	if m.opts.CI != nil {
		res.CIMS = wall(cis, 0)
		for _, r := range cis {
			res.CIStages = append(res.CIStages, r.stage)
		}
		res.CIMisses, res.CIExtra = runChecks(diff, fulls, cis)
		res.CIUnseen = unseenFailures(diff, fulls, cis)
		if len(forced) > 0 {
			res.ForcedMS = wall(forced, 0)
			for _, r := range forced {
				res.ForcedStages = append(res.ForcedStages, r.stage)
			}
			res.ForcedMisses, res.ForcedExtra = runChecks(diff, fulls, forced)
			res.ForcedUnseen = unseenFailures(diff, fulls, forced)
		}
		res.FullMS = wall(fulls, 0)
	}
	if m.opts.OnlyCI {
		return nil
	}
	for i := range res.Configs {
		res.Configs[i].Misses = missing(diff, selections[i])
	}
	res.PolicyMS, res.PolicyMode = wall(policy, 0), modes
	res.PredFullMS, res.PredSelMS = Estimate(m.current, timed.res, runtime.NumCPU())
	res.Calibration, res.SavingCalibration = m.hist.Calibration(), m.hist.SavingCalibration()
	if full := wall(fulls, 0); len(full) > 0 {
		slices.Sort(full)
		m.hist.ObserveWall(res.PredFullMS, full[len(full)/2])
	}
	res.FullMS, res.PkgMS, res.RunMS = wall(fulls, 0), wall(pkgs, timed.selectMS), wall(runs, timed.selectMS)
	res.FullTestMS, res.RunTestMS = elapsedMS(fulls), elapsedMS(runs)
	fm, rm := wall(fulls, 0), wall(runs, timed.selectMS)
	if len(fm) > 0 && len(rm) > 0 {
		slices.Sort(fm)
		slices.Sort(rm)
		m.hist.ObserveSaving(res.PredFullMS-res.PredSelMS, fm[len(fm)/2]-rm[len(rm)/2])
	}
	res.RunMisses, res.RunExtra = runChecks(diff, fulls, runs)
	if m.removed != nil {
		res.PruneMS = wall(pruned, timed.selectMS)
		res.PruneMisses = pruneMisses(diff, timed, m.removed)
	}
	return nil
}

type selection struct {
	res      Result
	all      bool
	failed   bool
	selectMS int64
}

func (m *measurer) selections(ctx context.Context, dir string, out *CommitResult) []selection {
	var sels []selection
	configs := append(slices.Clone(m.opts.Configs), m.opts.Timed)
	for _, lv := range configs {
		start := time.Now()
		res, err := SelectWith(ctx, dir, m.current, m.current.Base, m.opts.Patterns, lv)
		sel := selection{res: res, selectMS: time.Since(start).Milliseconds()}
		cr := ConfigResult{Levers: lv.String(), Selected: res.Selected, Total: res.Total, SelectMS: sel.selectMS, Packages: len(packagesOf(res))}
		if err != nil {
			sel.all, sel.failed, cr.Fallback = true, true, err.Error()
		}
		if res.Selected == res.Total && res.Total > 0 {
			sel.all = true
		}
		sels = append(sels, sel)
		out.Configs = append(out.Configs, cr)
	}
	return sels
}

func packagesOf(res Result) []string {
	set := map[string]bool{}
	for _, c := range res.Tests {
		set[c.Package] = true
	}
	for _, p := range res.Fresh {
		set[p] = true
	}
	return sortedSet(set)
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (m *measurer) snapshot(ctx context.Context) (string, error) {
	out, err := run(ctx, ".", "go", "env", "GOCACHE")
	if err != nil {
		return "", err
	}
	cache := strings.TrimSpace(string(out))
	snap := cache + ".vxaudit-snapshot"
	_ = os.RemoveAll(snap)
	if _, err := run(ctx, ".", "cp", "-al", cache, snap); err != nil {
		return "", fmt.Errorf("snapshot build cache: %w", err)
	}
	return snap, nil
}

func (m *measurer) cold(ctx context.Context, snap string, f func(cache string) timedRun) timedRun {
	cache := snap + ".run"
	_ = os.RemoveAll(cache)
	if _, err := run(ctx, ".", "cp", "-al", snap, cache); err != nil {
		return f("")
	}
	defer os.RemoveAll(cache)
	return f(cache)
}

func (m *measurer) runSelection(ctx context.Context, dir, cache string, sel selection, level string, removed map[testKeyed]bool) timedRun {
	if sel.failed || sel.all && removed == nil {
		return goTest(ctx, dir, cache, m.opts.Patterns...)
	}
	byPkg := map[string][]string{}
	for _, c := range sel.res.Tests {
		if removed[testKeyed{c.Package, c.Name}] && !specificReasons(c.Reasons) {
			continue
		}
		byPkg[c.Package] = append(byPkg[c.Package], c.Name)
	}
	total := timedRun{out: runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}}
	if level == "package" {
		return merge(total, runPackages(ctx, dir, cache, sel.res.Fresh, byPkg))
	}
	var pkgs []string
	var names []string
	for pkg, ns := range byPkg {
		pkgs = append(pkgs, pkg)
		names = append(names, ns...)
	}
	sort.Strings(pkgs)
	if len(pkgs) > 0 {
		total = merge(total, goTest(ctx, dir, cache, append([]string{"-run", testRegex(names)}, pkgs...)...))
	}
	if len(sel.res.Fresh) > 0 {
		total = merge(total, goTest(ctx, dir, cache, sel.res.Fresh...))
	}
	return total
}

func runPackages(ctx context.Context, dir, cache string, fresh []string, byPkg map[string][]string) timedRun {
	set := map[string]bool{}
	for p := range byPkg {
		set[p] = true
	}
	for _, p := range fresh {
		set[p] = true
	}
	pkgs := sortedSet(set)
	if len(pkgs) == 0 {
		return timedRun{out: runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}}
	}
	return goTest(ctx, dir, cache, pkgs...)
}

func testRegex(names []string) string {
	set := map[string]bool{}
	for _, n := range names {
		set[regexp.QuoteMeta(n)] = true
	}
	return "^(" + strings.Join(sortedSet(set), "|") + ")$"
}

func merge(a, b timedRun) timedRun {
	a.ms += b.ms
	a.out.elapsed += b.out.elapsed
	for k := range b.out.failed {
		a.out.failed[k] = true
	}
	for k := range b.out.present {
		a.out.present[k] = true
	}
	return a
}

func elapsedMS(runs []timedRun) []int64 {
	out := make([]int64, 0, len(runs))
	for _, r := range runs {
		out = append(out, int64(r.out.elapsed*1000))
	}
	return out
}

func wall(runs []timedRun, extra int64) []int64 {
	out := make([]int64, 0, len(runs))
	for _, r := range runs {
		out = append(out, r.ms+extra)
	}
	return out
}

func consistent(runs []timedRun) (failing, flaky map[testKeyed]bool) {
	count := map[testKeyed]int{}
	for _, r := range runs {
		for k := range r.out.failed {
			count[k]++
		}
	}
	failing, flaky = map[testKeyed]bool{}, map[testKeyed]bool{}
	for k, n := range count {
		if n == len(runs) {
			failing[k] = true
		} else {
			flaky[k] = true
		}
	}
	return failing, flaky
}

func changedOutcomes(before, after []timedRun) (map[testKeyed]bool, int) {
	fp, flakyP := consistent(before)
	fc, flakyC := consistent(after)
	diff := map[testKeyed]bool{}
	for k := range fc {
		if !fp[k] && !flakyP[k] {
			diff[k] = true
		}
	}
	for k := range fp {
		if !fc[k] && !flakyC[k] && presentIn(after, k) {
			diff[k] = true
		}
	}
	flaky := map[testKeyed]bool{}
	for k := range flakyP {
		flaky[k] = true
	}
	for k := range flakyC {
		flaky[k] = true
	}
	return diff, len(flaky)
}

func presentIn(runs []timedRun, k testKeyed) bool {
	for _, r := range runs {
		if r.out.present[k] {
			return true
		}
	}
	return false
}

func missing(diff map[testKeyed]bool, sel selection) []string {
	if sel.all {
		return nil
	}
	in := map[testKeyed]bool{}
	pkgs := map[string]bool{}
	for _, c := range sel.res.Tests {
		in[testKeyed{c.Package, c.Name}] = true
		pkgs[c.Package] = true
	}
	for _, p := range sel.res.Fresh {
		pkgs[p] = true
	}
	var out []string
	for k := range diff {
		if (k.Name == "" && !pkgs[k.Package]) || (k.Name != "" && !in[k] && !slices.Contains(sel.res.Fresh, k.Package)) {
			out = append(out, k.Package+"."+k.Name)
		}
	}
	sort.Strings(out)
	return out
}

func pruneMisses(diff map[testKeyed]bool, sel selection, removed map[testKeyed]bool) []string {
	var out []string
	for k := range diff {
		if removed[k] && prunedAway(sel, k) {
			out = append(out, k.Package+"."+k.Name)
		}
	}
	sort.Strings(out)
	return out
}

func runChecks(diff map[testKeyed]bool, fulls, runs []timedRun) ([]string, []string) {
	fc, _ := consistent(fulls)
	got := map[testKeyed]bool{}
	for _, r := range runs {
		for k := range r.out.failed {
			got[k] = true
		}
	}
	var miss, extra []string
	for k := range fc {
		if diff[k] && !got[k] {
			miss = append(miss, k.Package+"."+k.Name)
		}
	}
	for k := range got {
		if !fc[k] && !presentFailing(fulls, k) {
			extra = append(extra, k.Package+"."+k.Name)
		}
	}
	sort.Strings(miss)
	sort.Strings(extra)
	return miss, extra
}

func unseenFailures(diff map[testKeyed]bool, fulls, runs []timedRun) []string {
	fc, _ := consistent(fulls)
	var out []string
	for k := range fc {
		if !diff[k] && !presentFailing(runs, k) {
			out = append(out, k.Package+"."+k.Name)
		}
	}
	sort.Strings(out)
	return out
}

func presentFailing(runs []timedRun, k testKeyed) bool {
	for _, r := range runs {
		if r.out.failed[k] {
			return true
		}
	}
	return false
}

func loadRemoved(path string) (map[testKeyed]bool, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read prune report: %w", err)
	}
	var rep struct {
		Mutation struct {
			Prune *struct {
				Proven  bool `json:"proven"`
				Removed []struct {
					Package string `json:"package"`
					Name    string `json:"name"`
				} `json:"removed"`
			} `json:"prune"`
		} `json:"mutation"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, fmt.Errorf("decode prune report: %w", err)
	}
	if rep.Mutation.Prune == nil || !rep.Mutation.Prune.Proven {
		return nil, errors.New("prune report has no proven prune")
	}
	out := map[testKeyed]bool{}
	for _, r := range rep.Mutation.Prune.Removed {
		out[testKeyed{r.Package, r.Name}] = true
	}
	return out, nil
}

func specificReasons(reasons []string) bool {
	for _, r := range reasons {
		for _, p := range []string{"covers changed", "declaration ", "mentions changed", "new test", "test "} {
			if strings.HasPrefix(r, p) && !strings.HasPrefix(r, "test file changed") {
				return true
			}
		}
	}
	return false
}

func prunedAway(sel selection, k testKeyed) bool {
	if slices.Contains(sel.res.Fresh, k.Package) {
		return false
	}
	for _, c := range sel.res.Tests {
		if c.Package == k.Package && c.Name == k.Name {
			return !specificReasons(c.Reasons)
		}
	}
	return true
}

const (
	policyMinSaved = 300
)

func (m *measurer) policy(ctx context.Context, dir, cache string) (timedRun, string) {
	cpus := runtime.NumCPU()
	ratio := m.hist.Calibration()
	saving := m.hist.SavingCalibration()
	est, _ := Estimate(m.current, Result{}, cpus)
	if int64(float64(BestSaving(m.current, cpus))*ratio*saving) < max(policyMinSaved, int64(float64(est)*ratio)/10) {
		return goTest(ctx, dir, cache, m.opts.Patterns...), "plain"
	}
	start := time.Now()
	fctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan timedRun, 1)
	go func() { done <- goTest(fctx, dir, cache, m.opts.Patterns...) }()
	res, err := SelectWith(ctx, dir, m.current, m.current.Base, m.opts.Patterns, m.opts.Timed)
	if err == nil && res.Selected < res.Total {
		full, sel := Estimate(m.current, res, cpus)
		if int64(float64(full-sel)*ratio*saving) >= max(policyMinSaved, int64(float64(full)*ratio)/10) {
			cancel()
			<-done
			run := m.runSelection(ctx, dir, cache, selection{res: res}, "test", nil)
			run.ms = time.Since(start).Milliseconds()
			return run, "selected"
		}
	}
	r := <-done
	r.ms = time.Since(start).Milliseconds()
	return r, "full"
}

func (m *measurer) cold2(ctx context.Context, snap string, f func(cache string) (timedRun, string)) (timedRun, string) {
	cache := snap + ".run"
	_ = os.RemoveAll(cache)
	if _, err := run(ctx, ".", "cp", "-al", snap, cache); err != nil {
		return f("")
	}
	defer os.RemoveAll(cache)
	return f(cache)
}

func sortedKeyNames(set map[testKeyed]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k.Package+"."+k.Name)
	}
	slices.Sort(out)
	return out
}

func (m *measurer) writeMap() (string, error) {
	dir := filepath.Join(m.tmp, "ci")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("ci dir: %w", err)
	}
	path := filepath.Join(dir, "map.json")
	return path, Save(path, m.current)
}

func (m *measurer) ciRun(ctx context.Context, dir, cache, mapPath string) timedRun {
	return m.ciRunWith(ctx, m.opts.CI, dir, cache, mapPath)
}

func (m *measurer) ciRunWith(ctx context.Context, runner CIRunner, dir, cache, mapPath string) timedRun {
	o := runner(ctx, dir, cache, mapPath, m.current.Base)
	out := runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}
	for _, f := range o.Failed {
		k := testKeyed(f)
		out.failed[k], out.present[k] = true, true
	}
	return timedRun{ms: o.MS, out: out, stage: o.Stage}
}

func order(shuffle bool, full, ci func()) []func() {
	if shuffle && rand.IntN(2) == 0 {
		return []func(){ci, full}
	}
	return []func(){full, ci}
}
