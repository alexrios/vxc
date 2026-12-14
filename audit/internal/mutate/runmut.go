package mutate

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

var environmentFailure = regexp.MustCompile(`(?i)address already in use|bind:|too many open files|text file busy|resource temporarily unavailable|permission denied|no such file or directory|connection refused|file exists|directory not empty|i/o timeout|deadline exceeded|context canceled|timed out|timeout|too slow|too long|elapsed|within`)

var failLine = regexp.MustCompile(`(?m)^--- FAIL: (\S+)`)

type task struct {
	mutant int
	tests  []testID
}

type stage struct {
	pkg   *pkgRun
	names []string
}

type taskResult struct {
	killed    bool
	timedOut  bool
	suspect   bool
	skipped   bool
	contended bool
	signal    bool
	killers   []testID
	wall      time.Duration
	err       error
}

func (p *pkgRun) runMutants(ctx context.Context) error {
	start := p.opts.Clock.Now()
	defer func() {
		p.result.TaskMS = ms(p.opts.Clock.Since(start))
		p.result.MutateMS += p.result.TaskMS
	}()
	tasks := p.orderTasks(p.buildTasks())
	for _, t := range tasks {
		p.result.EstimateMS += ms(p.taskCost(t))
	}
	p.opts.prog.raise(len(tasks))
	results := make([]taskResult, len(tasks))
	screened := p.screenUnsafe(ctx, tasks)
	traceSpan("schedule", func() {
		p.schedule(len(tasks), func(i int) bool { return p.mod.anyUnsafe(tasks[i].tests) && screened[i] == nil }, func(i int) bool {
			defer p.opts.prog.step()
			if screened[i] != nil {
				results[i] = *screened[i]
				return false
			}
			if p.holdsBack(ctx, tasks[i]) {
				results[i].skipped = true
				return false
			}
			results[i] = p.runTask(ctx, tasks[i])
			if ctx.Err() != nil {
				results[i] = taskResult{skipped: true}
			}
			return results[i].suspect
		})
	})
	merged := make([][]taskResult, len(p.mutants))
	cut := make([]bool, len(p.mutants))
	for i, r := range results {
		if r.err != nil {
			return r.err
		}
		if r.skipped {
			cut[tasks[i].mutant] = true
			continue
		}
		merged[tasks[i].mutant] = append(merged[tasks[i].mutant], r)
	}
	p.result.Executions += len(tasks)
	for i, rs := range merged {
		if p.hit[i] {
			continue
		}
		if !p.selected(i) {
			p.mutants[i].Status = report.Skipped
			p.count(report.Skipped)
			continue
		}
		if cut[i] && !anyKilled(rs) {
			p.mutants[i].Status = report.Skipped
			p.cut++
			continue
		}
		p.settle(i, rs)
	}
	return nil
}

func (p *pkgRun) verify(ctx context.Context, final bool) error {
	start := p.opts.Clock.Now()
	defer func() {
		p.result.VerifyMS += ms(p.opts.Clock.Since(start))
		p.result.MutateMS += ms(p.opts.Clock.Since(start))
		if final {
			p.settleUnverified()
		}
	}()
	if ctx.Err() != nil {
		return nil
	}
	var err error
	traceSpan("probe-blind", func() { err = p.probeBlind(ctx) })
	if err != nil {
		return err
	}
	traceSpan("vote-map-order", func() { err = p.voteMapOrder(ctx) })
	if err != nil {
		return err
	}
	traceSpan("verify-contended", func() { err = p.verifyContended(ctx) })
	if err != nil {
		return err
	}
	traceSpan("confirm-timeouts", func() { err = p.confirmTimeouts(ctx) })
	if err != nil {
		return err
	}
	traceSpan("recheck-settled", func() { err = p.recheckSettled(ctx) })
	if err != nil {
		return err
	}
	traceSpan("confirm-survivors", func() { err = p.confirmSurvivors(ctx) })
	if err != nil {
		return err
	}
	traceSpan("confirm-standalone", func() { err = p.confirmStandalone(ctx) })
	return err
}

func (p *pkgRun) screenUnsafe(ctx context.Context, tasks []task) []*taskResult {
	out := make([]*taskResult, len(tasks))
	if p.opts.Jobs <= 1 || p.opts.Selection != "cover" || p.opts.Matrix || len(p.mod.unsafe) == 0 {
		return out
	}
	var idx []int
	subsets := make([][]testID, len(tasks))
	for i, t := range tasks {
		if !p.mod.anyUnsafe(t.tests) {
			continue
		}
		for _, id := range t.tests {
			if !p.mod.unsafe[id] {
				subsets[i] = append(subsets[i], id)
			}
		}
		if len(subsets[i]) > 0 {
			idx = append(idx, i)
		}
	}
	traceSpan("screen-unsafe", func() {
		parallel(p.opts.Jobs, len(idx), func(k int) {
			i := idx[k]
			if p.holdsBack(ctx, tasks[i]) {
				return
			}
			r := p.runTask(ctx, task{mutant: tasks[i].mutant, tests: subsets[i]})
			if r.killed && !r.suspect && !r.timedOut && r.err == nil && ctx.Err() == nil {
				out[i] = &r
			}
		})
	})
	return out
}

func anyKilled(rs []taskResult) bool {
	for _, r := range rs {
		if r.killed {
			return true
		}
	}
	return false
}

func (p *pkgRun) buildTasks() []task {
	var tasks []task
	for i := range p.covering {
		if !p.hit[i] && p.selected(i) {
			tasks = append(tasks, p.tasksFor(i)...)
		}
	}
	return tasks
}

func (p *pkgRun) tasksFor(i int) []task {
	ids := p.deterministicCovering(i)
	if len(ids) == 0 {
		return nil
	}
	if p.opts.Matrix {
		tasks := make([]task, len(ids))
		for k, id := range ids {
			tasks[k] = task{mutant: i, tests: []testID{id}}
		}
		return tasks
	}
	return []task{{mutant: i, tests: ids}}
}

func (m *modRun) timeout(st stage) time.Duration {
	d := m.rawTimeout(st)
	if m.opts.MaxTimeout > 0 {
		d = min(d, m.opts.MaxTimeout)
	}
	return d
}

func (m *modRun) rawTimeout(st stage) time.Duration {
	if m.opts.Selection != "cover" {
		return max(m.opts.MinTimeout, time.Duration(m.opts.TimeoutFactor*float64(st.pkg.wholeWall)))
	}
	var elapsed time.Duration
	for _, n := range st.names {
		elapsed += m.procs[testID{Pkg: st.pkg.pkg.ImportPath, Name: n}]
	}
	return max(m.opts.MinTimeout, time.Duration(m.opts.TimeoutFactor*float64(elapsed))+st.pkg.overhead)
}

func (m *modRun) stages(ids []testID) []stage {
	if m.opts.Selection != "cover" || m.opts.Matrix || len(ids) < 2 {
		return m.byPackage(ids)
	}
	var steady, volatile []testID
	for _, id := range ids {
		if m.volatileTest(id) {
			volatile = append(volatile, id)
		} else {
			steady = append(steady, id)
		}
	}
	var out []stage
	if len(steady) > 0 {
		out = append(m.byPackage(steady[:1]), m.byPackage(steady[1:])...)
	}
	return append(out, m.byPackage(volatile)...)
}

func (m *modRun) byPackage(ids []testID) []stage {
	var stages []stage
	index := map[string]int{}
	for _, id := range ids {
		i, ok := index[id.Pkg]
		if !ok {
			i = len(stages)
			index[id.Pkg] = i
			stages = append(stages, stage{pkg: m.byPath[id.Pkg]})
		}
		stages[i].names = append(stages[i].names, id.Name)
	}
	return stages
}

func (p *pkgRun) runTask(ctx context.Context, t task) taskResult {
	var total taskResult
	for _, st := range p.mod.stages(t.tests) {
		r := p.execute(ctx, t.mutant, st)
		total.wall += r.wall
		total.timedOut = total.timedOut || r.timedOut
		total.suspect = total.suspect || r.suspect
		total.contended = total.contended || r.contended
		if r.timedOut {
			total.killers = append(total.killers, r.killers...)
		}
		if r.err != nil || r.killed || r.timedOut {
			total.err, total.killed, total.killers, total.contended, total.signal = r.err, r.killed, r.killers, r.contended, r.signal
			return total
		}
	}
	return total
}

func (p *pkgRun) execute(ctx context.Context, mutant int, st stage) taskResult {
	env := childEnv(p.opts.Env, engine.MutantEnv+"="+strconv.Itoa(p.sites[mutant].ID))
	if scratch, cleanup := p.mod.scratchDir(p.opts.Jobs); scratch != "" {
		defer cleanup()
		env = append(env, "TMPDIR="+scratch)
	}
	args := []string{"-test.count=1", "-test.failfast"}
	if p.opts.Selection == "cover" || p.opts.Matrix {
		args = append(args, "-test.run", quoteNames(st.names))
	}
	res := runStackBoundBinary(ctx, st.pkg.pkg.Dir, env, p.mod.timeout(st), p.residentLimit(), st.pkg.mutBinary, args...)
	if res.StackKill {
		p.markStackKill(mutant)
	}
	if res.Rescued {
		p.stackMu.Lock()
		p.result.StackRescued++
		p.stackMu.Unlock()
	}
	out := taskResult{wall: res.Wall, err: res.Err, timedOut: res.TimedOut, killed: res.Failed, contended: res.Contended || res.starved()}
	out.suspect = res.Failed && environmentFailure.Match(res.Out)
	out.signal = res.starved() || out.suspect
	if res.Failed {
		out.killers = killers(res.Out, st, p.opts.Matrix)
	}
	if res.TimedOut && p.opts.Matrix {
		out.killers = killers(nil, st, true)
	}
	return out
}

func killers(out []byte, st stage, matrix bool) []testID {
	var ids []testID
	if matrix {
		for _, n := range st.names {
			ids = append(ids, testID{Pkg: st.pkg.pkg.ImportPath, Name: n})
		}
		return ids
	}
	for _, m := range failLine.FindAllSubmatch(out, -1) {
		ids = append(ids, testID{Pkg: st.pkg.pkg.ImportPath, Name: string(m[1])})
	}
	if len(ids) == 0 && len(st.names) == 1 {
		return []testID{{Pkg: st.pkg.pkg.ImportPath, Name: st.names[0]}}
	}
	return ids
}

func (p *pkgRun) settle(i int, rs []taskResult) {
	m := &p.mutants[i]
	risky := p.riskyCovering(i)
	if p.opts.Verdict == VerdictVotes {
		risky = nil
	}
	if len(rs) == 0 && len(risky) > 0 {
		m.Covering = displayTests(p.pkg.ImportPath, p.covering[i])
		m.Status = report.Nondeterministic
		m.NondeterministicBy = displayTests(p.pkg.ImportPath, risky)
		p.count(m.Status)
		return
	}
	if len(rs) == 0 {
		m.Status = report.NotCovered
		p.count(m.Status)
		return
	}
	m.Covering = displayTests(p.pkg.ImportPath, p.covering[i])
	set := map[testID]bool{}
	var killed, timedOut bool
	for _, r := range rs {
		m.RunMS += ms(r.wall)
		killed = killed || r.killed
		timedOut = timedOut || r.timedOut
		if r.contended && (r.timedOut || (r.killed && (r.signal || p.anySuspect(r.killers)))) {
			p.markContended(i)
		}
		for _, k := range r.killers {
			set[k] = true
		}
	}
	m.KilledBy = displayTests(p.pkg.ImportPath, sortedIDs(set))
	vtracef(p.opts.Host, "settle %s:%d %s killed=%v timedOut=%v contended=%v signal=%v", m.File, m.Line, m.Operator, killed, timedOut, p.contended[i], len(rs) > 0 && rs[0].signal)
	if killed {
		p.killedBy[i] = p.killingTests(i, set)
	}
	switch {
	case killed:
		m.Status = report.Killed
	case timedOut:
		m.Status = report.TimedOut
	case len(risky) > 0:
		m.Status = report.Nondeterministic
		m.NondeterministicBy = displayTests(p.pkg.ImportPath, risky)
	default:
		m.Status = report.Survived
	}
	p.count(m.Status)
}

func (p *pkgRun) anySuspect(ids []testID) bool {
	for _, id := range ids {
		if p.mod.suspectTest(id) {
			return true
		}
	}
	return false
}

func (p *pkgRun) killingTests(i int, set map[testID]bool) []testID {
	var out []testID
	for _, id := range p.covering[i] {
		if set[id] {
			out = append(out, id)
		}
	}
	return out
}

func (p *pkgRun) count(status report.Status) {
	p.tally(status, 1)
}

func (p *pkgRun) tally(status report.Status, delta int) {
	switch status {
	case report.Killed:
		p.result.Killed += delta
	case report.TimedOut:
		p.result.TimedOut += delta
	case report.Survived:
		p.result.Survived += delta
	case report.NotCovered:
		p.result.NotCovered += delta
	case report.Unstable:
		p.result.Unstable += delta
	case report.Nondeterministic:
		p.result.Nondeterministic += delta
	case report.Unverified:
		p.result.Unverified += delta
	}
}

func (p *pkgRun) riskyCovering(i int) []testID {
	var out []testID
	for _, id := range p.covering[i] {
		if p.mod.riskyTest(id) {
			out = append(out, id)
		}
	}
	return out
}

func (p *pkgRun) deterministicCovering(i int) []testID {
	if p.opts.Verdict == VerdictVotes {
		return p.covering[i]
	}
	var out []testID
	for _, id := range p.covering[i] {
		if !p.mod.riskyTest(id) {
			out = append(out, id)
		}
	}
	return out
}

func (p *pkgRun) markUncovered() {
	if !p.coverageDone || p.unprepared || len(p.covering) != len(p.mutants) {
		return
	}
	for i := range p.mutants {
		if p.mutants[i].Status == "" && len(p.covering[i]) == 0 {
			p.mutants[i].Status = report.NotCovered
		}
	}
}

func (p *pkgRun) markStackKill(mutant int) {
	p.stackMu.Lock()
	defer p.stackMu.Unlock()
	p.mutants[mutant].StackOverflow = true
}
