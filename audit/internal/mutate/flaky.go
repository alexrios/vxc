package mutate

import (
	"context"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

const flakyBaselineReruns = 2

const survivorVotes = 3

const cleanKillAttempts = 3

const clockSurvivorRechecks = 3

const slowRecheckWall = 100 * time.Millisecond

type recheck struct {
	status  report.Status
	killers []testID
	votes   []report.Status
	wall    time.Duration
	runs    int
	err     error
}

type rerunResult struct {
	killed  bool
	loaded  bool
	killers []testID
	wall    time.Duration
	runs    int
	err     error
}

func (p *pkgRun) recheckSettled(ctx context.Context) error {
	if p.opts.Recheck == RecheckOff {
		return nil
	}
	standalone := p.standaloneSupersedes()
	var idx []int
	for i := range p.mutants {
		if s := p.mutants[i].Status; !p.hit[i] && !p.voted[i] && !p.isUnverified(i) && !standalone[i] && ((s == report.Killed && !p.soloKilled[i] && p.killNeedsRecheck(i)) || (s == report.Survived && (p.survivorNeedsRecheck(i) || p.contendedSurvivor(i)))) {
			idx = append(idx, i)
		}
	}
	for _, i := range idx {
		m := &p.mutants[i]
		vtracef(p.opts.Host, "recheck-queued %s:%d %s was=%s contended=%v suspect=%v", m.File, m.Line, m.Operator, m.Status, p.contended[i], p.suspectTests(i))
	}
	outcomes := make([]recheck, len(idx))
	p.schedule(len(idx), func(k int) bool {
		return p.recheckNeedsQuiet(idx[k])
	}, func(k int) bool {
		if p.holdVerify(idx[k], nil) {
			return false
		}
		outcomes[k] = p.recheck(ctx, idx[k])
		return outcomes[k].status == report.Unstable
	})
	for k, i := range idx {
		if p.isUnverified(i) || outcomes[k].status == "" {
			continue
		}
		if outcomes[k].err != nil {
			return outcomes[k].err
		}
		m := &p.mutants[i]
		vtracef(p.opts.Host, "recheck-done %s:%d %s was=%s now=%s runs=%d", m.File, m.Line, m.Operator, m.Status, outcomes[k].status, outcomes[k].runs)
		p.applyRecheck(i, outcomes[k])
	}
	return nil
}

func (p *pkgRun) recheckNeedsQuiet(i int) bool {
	if p.mod.anyUnsafe(p.covering[i]) {
		return true
	}
	if p.mutants[i].Status != report.Survived {
		return p.anyClockSuspect(p.killedBy[i]) || len(p.suspectTests(i)) > 0
	}
	if p.contended[i] {
		return true
	}
	g := p.mod.riskGraph()
	for _, id := range p.suspectTests(i) {
		if !g.randomTest(id) || g.clockTest(id) || p.mod.clockTest(id) || p.nondet[id.Name] || p.flakyTests[id.Name] {
			return true
		}
	}
	return false
}

func (p *pkgRun) recheck(ctx context.Context, i int) recheck {
	was := p.mutants[i].Status
	out := recheck{status: was}
	passes := 1
	if p.needsVotes(i, was) {
		passes = survivorVotes - 1
	}
	clock := was == report.Survived && p.opts.Verdict != VerdictVotes && p.clockCovered(i)
	if clock {
		passes = max(passes, clockSurvivorRechecks)
	}
	for range passes {
		again := p.rerunClean(ctx, i, p.recheckTasks(i, was))
		vtracef(p.opts.Host, "recheck-run %s:%d tests=%v killed=%v wall=%s", p.mutants[i].File, p.mutants[i].Line, p.recheckTasks(i, was), again.killed, again.wall)
		out.wall += again.wall
		out.runs += again.runs
		if stop := p.judgeRecheck(ctx, i, was, again, &out); stop {
			return out
		}
		if clock && again.wall > slowRecheckWall {
			break
		}
	}
	return out
}

func (p *pkgRun) judgeRecheck(ctx context.Context, i int, was report.Status, again rerunResult, out *recheck) bool {
	reduced := !p.opts.Matrix && was == report.Killed && len(p.killedBy[i]) > 0
	if again.err == nil && reduced && again.killed != (was == report.Killed) {
		full := p.rerun(ctx, i, p.tasksFor(i))
		again.killed, again.err, again.killers = full.killed, full.err, full.killers
		out.wall += full.wall
		out.runs += full.runs
	}
	if again.err != nil {
		out.err = again.err
		return true
	}
	if again.killed != (was == report.Killed) {
		out.status = report.Unstable
		out.votes = []report.Status{was, report.Survived}
		if again.killed {
			out.votes[1] = report.Killed
			out.killers = again.killers
		}
		return true
	}
	return false
}

func (p *pkgRun) runOne(ctx context.Context, t task) taskResult {
	if p.rerunHook != nil {
		return p.rerunHook(t)
	}
	return p.runTask(ctx, t)
}

func (p *pkgRun) rerun(ctx context.Context, i int, tasks []task) rerunResult {
	var out rerunResult
	set := map[testID]bool{}
	for _, t := range tasks {
		r := p.runOne(ctx, t)
		out.runs++
		out.wall += r.wall
		if r.err != nil {
			out.err = r.err
			return out
		}
		out.killed = out.killed || r.killed
		out.loaded = out.loaded || (r.killed && (r.contended || r.signal))
		for _, k := range r.killers {
			set[k] = true
		}
		if out.killed {
			break
		}
	}
	out.killers = sortedIDs(set)
	return out
}

func (p *pkgRun) rerunClean(ctx context.Context, i int, tasks []task) rerunResult {
	out := p.rerun(ctx, i, tasks)
	for attempt := 1; attempt < cleanKillAttempts && out.err == nil && out.killed && out.loaded; attempt++ {
		next := p.rerun(ctx, i, tasks)
		next.wall += out.wall
		next.runs += out.runs
		out = next
	}
	return out
}

func (p *pkgRun) applyRecheck(i int, r recheck) {
	m := &p.mutants[i]
	m.RunMS += ms(r.wall)
	p.result.Executions += r.runs
	if r.status == report.Unstable {
		if p.opts.Recheck == RecheckAll {
			would := m.Status == report.Killed || len(p.suspectTests(i)) > 0
			m.WouldTarget = &would
		}
		m.Votes = r.votes
		if r.votes[0] == report.Survived && len(r.killers) > 0 && p.opts.Verdict != VerdictVotes {
			m.NondeterministicBy = displayTests(p.pkg.ImportPath, r.killers)
			p.reclassify(i, report.Nondeterministic)
			return
		}
		if by := p.volatileOf(p.killedBy[i]); r.votes[0] == report.Killed && p.opts.Verdict != VerdictVotes && len(by) > 0 {
			m.NondeterministicBy = displayTests(p.pkg.ImportPath, by)
			p.reclassify(i, report.Nondeterministic)
			return
		}
		p.reclassify(i, report.Unstable)
	}
}

func (p *pkgRun) recheckTasks(i int, was report.Status) []task {
	if was == report.Killed && len(p.killedBy[i]) > 0 && !p.opts.Matrix {
		return []task{{mutant: i, tests: p.killedBy[i]}}
	}
	if was == report.Survived && p.opts.Recheck == RecheckTargeted && !p.contended[i] {
		return p.suspectTasks(i)
	}
	return p.tasksFor(i)
}

func (p *pkgRun) needsVotes(i int, was report.Status) bool {
	switch was {
	case report.Survived:
		return len(p.suspectTests(i)) > 0
	case report.Killed:
		return p.anySuspect(p.killedBy[i]) || len(p.suspectTests(i)) > 0
	}
	return false
}

func (p *pkgRun) volatileOf(ids []testID) []testID {
	var out []testID
	for _, id := range ids {
		if p.mod.riskGraph().test(id) {
			out = append(out, id)
		}
	}
	return out
}

func (p *pkgRun) killNeedsRecheck(i int) bool {
	if p.opts.Recheck != RecheckTargeted || len(p.killedBy[i]) == 0 || p.contended[i] {
		return true
	}
	return p.anyClockSuspect(p.killedBy[i])
}

func (p *pkgRun) anyClockSuspect(ids []testID) bool {
	for _, id := range ids {
		if p.mod.clockSuspect(id) {
			return true
		}
	}
	return false
}

func (p *pkgRun) survivorNeedsRecheck(i int) bool {
	switch p.opts.Recheck {
	case RecheckKills:
		return false
	case RecheckTargeted:
		return len(p.suspectTests(i)) > 0
	}
	return true
}

func (p *pkgRun) suspectTests(i int) []testID {
	var out []testID
	for _, id := range p.deterministicCovering(i) {
		if p.mod.clockSuspect(id) {
			out = append(out, id)
		}
	}
	return out
}

func (p *pkgRun) suspectTasks(i int) []task {
	return []task{{mutant: i, tests: p.suspectTests(i)}}
}

func (p *pkgRun) contendedSurvivor(i int) bool {
	switch p.opts.Recheck {
	case RecheckOff, RecheckKills:
		return false
	}
	return p.contended[i]
}

func (p *pkgRun) clockCovered(i int) bool {
	g := p.mod.riskGraph()
	for _, id := range p.deterministicCovering(i) {
		if g.clockTest(id) {
			return true
		}
	}
	return false
}
