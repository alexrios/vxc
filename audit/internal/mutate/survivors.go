package mutate

import (
	"context"
	"slices"

	"github.com/versatile-sh/vxc/audit/report"
)

func (p *pkgRun) confirmSurvivors(ctx context.Context) error {
	if !p.opts.ConfirmSurvivors || p.opts.Selection != "cover" {
		return nil
	}
	voted := p.standaloneSupersedes()
	var idx []int
	for i := range p.mutants {
		if !p.hit[i] && p.mutants[i].Status == report.Survived && !p.deferredOut(i) && !voted[i] {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil
	}
	inFunction := map[string]map[string]bool{}
	for j := range p.mutants {
		key := p.mutants[j].File + "\x00" + p.mutants[j].Function
		if inFunction[key] == nil {
			inFunction[key] = map[string]bool{}
		}
		for _, id := range p.covering[j] {
			inFunction[key][id.Name] = true
		}
	}
	outcomes := make([]survivorOutcome, len(idx))
	reach := func(k int) map[string]bool {
		return inFunction[p.mutants[idx[k]].File+"\x00"+p.mutants[idx[k]].Function]
	}
	skip := p.unreachedByCandidates(ctx, idx, reach)
	var todo []int
	for k := range idx {
		if skip[k] {
			outcomes[k] = survivorOutcome{status: report.Survived}
			continue
		}
		todo = append(todo, k)
	}
	p.schedule(len(todo), func(j int) bool {
		k := todo[j]
		if p.opts.Verdict == VerdictVotes && p.stateSignal(idx[k]) {
			return p.anyUnsafeTest()
		}
		return p.mod.anyUnsafe(p.covering[idx[k]])
	}, func(j int) bool {
		k := todo[j]
		outcomes[k] = p.unrunTests(ctx, idx[k], reach(k))
		return false
	})
	for k, i := range idx {
		if outcomes[k].err == nil && outcomes[k].status == report.Killed {
			outcomes[k] = p.verifySurvivorKill(ctx, i, outcomes[k], inFunction[p.mutants[i].File+"\x00"+p.mutants[i].Function])
		}
		if outcomes[k].err != nil {
			return outcomes[k].err
		}
		p.applySurvivor(i, outcomes[k])
	}
	return nil
}

type survivorOutcome struct {
	status  report.Status
	killers []testID
	runs    int
	rerun   bool
	err     error
}

func (p *pkgRun) unrunTests(ctx context.Context, i int, reachesFunction map[string]bool) survivorOutcome {
	out := survivorOutcome{status: report.Survived}
	names := p.candidateNames(i, reachesFunction)
	if len(names) == 0 {
		return out
	}
	st := stage{pkg: p, names: names}
	first := p.execute(ctx, i, st)
	out.runs++
	out.rerun = true
	if first.err != nil {
		out.err = first.err
		return out
	}
	if !first.killed || first.suspect {
		return out
	}
	again := p.execute(ctx, i, st)
	out.runs++
	switch {
	case again.err != nil:
		out.err = again.err
	case again.killed:
		out.status, out.killers = report.Killed, first.killers
	default:
		out.status, out.killers = report.Nondeterministic, first.killers
	}
	return out
}

func (p *pkgRun) verifySurvivorKill(ctx context.Context, i int, was survivorOutcome, reaches map[string]bool) survivorOutcome {
	again := p.unrunTests(ctx, i, reaches)
	again.runs += was.runs
	if again.err != nil || again.status == report.Killed {
		return again
	}
	return survivorOutcome{status: report.Nondeterministic, killers: was.killers, runs: again.runs, rerun: true}
}

func (p *pkgRun) candidateNames(i int, reachesFunction map[string]bool) []string {
	whole := p.opts.Verdict == VerdictVotes && p.stateSignal(i)
	ran := map[string]bool{}
	if !p.coveredByRisky(i) {
		for _, id := range p.deterministicCovering(i) {
			ran[id.Name] = true
		}
	}
	var names []string
	for _, in := range p.infos {
		if whole {
			names = append(names, in.Name)
			continue
		}
		if ran[in.Name] || !reachesFunction[in.Name] || (p.reaching != nil && !p.reaching[in.Name]) {
			continue
		}
		names = append(names, in.Name)
	}
	return names
}

func (p *pkgRun) applySurvivor(i int, o survivorOutcome) {
	p.result.Executions += o.runs
	if o.rerun {
		p.result.SurvivorsRerun++
	}
	if o.status == report.Survived {
		return
	}
	m := &p.mutants[i]
	if o.status == report.Killed {
		p.killedBy[i] = slices.Clone(o.killers)
		m.KilledBy = displayTests(p.pkg.ImportPath, sortedIDs(idSet(o.killers)))
	}
	if o.status == report.Nondeterministic {
		m.NondeterministicBy = displayTests(p.pkg.ImportPath, sortedIDs(idSet(o.killers)))
	}
	p.reclassify(i, o.status)
}

func idSet(ids []testID) map[testID]bool {
	set := map[testID]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func (p *pkgRun) anyUnsafeTest() bool {
	for _, in := range p.infos {
		if p.mod.unsafe[testID{Pkg: p.pkg.ImportPath, Name: in.Name}] {
			return true
		}
	}
	return false
}

func (p *pkgRun) stateSignal(i int) bool {
	if p.coveredByRisky(i) || p.coveredByClock(i) {
		return true
	}
	for _, id := range p.covering[i] {
		if p.mod.stateTest(id) {
			return true
		}
	}
	return false
}

func (p *pkgRun) coveredByRisky(i int) bool {
	for _, id := range p.covering[i] {
		if p.mod.riskyTest(id) {
			return true
		}
	}
	return false
}
