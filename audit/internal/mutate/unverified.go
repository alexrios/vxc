package mutate

import (
	"sort"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

const (
	taskShare        = 0.5
	reasonBudget     = "budget"
	unverifiedMargin = 2
)

func (p *pkgRun) isUnverified(i int) bool {
	p.unverMu.Lock()
	defer p.unverMu.Unlock()
	return p.unverified[i]
}

func (p *pkgRun) deferredOut(i int) bool {
	p.unverMu.Lock()
	defer p.unverMu.Unlock()
	return p.restrict != nil && !p.restrict[i]
}

func (p *pkgRun) verifyCost(i int, tests []testID) time.Duration {
	if tests == nil {
		tests = p.killedBy[i]
	}
	if len(tests) == 0 {
		tests = p.deterministicCovering(i)
	}
	return p.taskCost(task{mutant: i, tests: tests})
}

func (p *pkgRun) holdVerify(i int, tests []testID) bool {
	p.unverMu.Lock()
	defer p.unverMu.Unlock()
	if p.restrict != nil && !p.restrict[i] {
		return true
	}
	if !p.opts.budgeted() {
		return false
	}
	if p.unverified[i] {
		return true
	}
	limit := p.opts.Deadline
	if !p.verifyEnd.IsZero() && p.verifyEnd.Before(limit) {
		limit = p.verifyEnd
	}
	if fitsBudget(p.opts.Clock.Now(), limit, p.verifyCost(i, tests)) {
		return false
	}
	if p.verifyEnd.IsZero() {
		if p.unverified == nil {
			p.unverified = map[int]bool{}
		}
		p.unverified[i] = true
		return true
	}
	if p.held == nil {
		p.held = map[int]bool{}
	}
	p.held[i] = true
	return true
}

func (p *pkgRun) deferHeld() {
	p.unverMu.Lock()
	if p.held == nil {
		p.held = map[int]bool{}
	}
	p.restrict, p.held = p.held, nil
	p.verifyEnd = time.Time{}
	p.unverMu.Unlock()
}

func (p *pkgRun) settleUnverified() {
	p.unverMu.Lock()
	idx := make([]int, 0, len(p.unverified))
	for i := range p.unverified {
		idx = append(idx, i)
	}
	p.unverMu.Unlock()
	sort.Ints(idx)
	for _, i := range idx {
		m := &p.mutants[i]
		m.Reason = reasonBudget
		m.Suspect = p.suspectReason(i)
		p.reclassify(i, report.Unverified)
	}
}

func (p *pkgRun) pendingVerification() (n int, cost time.Duration) {
	for i := range p.mutants {
		if p.restrict != nil && !p.restrict[i] {
			continue
		}
		switch p.mutants[i].Status {
		case report.Killed, report.Survived, report.TimedOut:
			n++
			cost += p.verifyCost(i, nil)
		}
	}
	return n, cost
}

func cheapestFirst(pkgs []*pkgRun) []*pkgRun {
	type ranked struct {
		p    *pkgRun
		each float64
	}
	rs := make([]ranked, len(pkgs))
	for k, p := range pkgs {
		n, cost := p.pendingVerification()
		each := 0.0
		if n > 0 {
			each = float64(cost) / float64(n)
		}
		rs[k] = ranked{p, each}
	}
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].each < rs[b].each })
	out := make([]*pkgRun, len(rs))
	for k, r := range rs {
		out[k] = r.p
	}
	return out
}

func (p *pkgRun) suspectReason(i int) string {
	g := p.mod.riskGraph()
	id := func(t testID) string { return t.Pkg + "." + t.Name }
	switch {
	case p.mutants[i].Status == report.TimedOut:
		return "timeout"
	case p.mapOrder[i]:
		return "map-order"
	case p.contended[i]:
		return "contended"
	case p.opts.Recheck != RecheckTargeted:
		return "recheck-" + p.opts.Recheck
	}
	tests := p.killedBy[i]
	if p.mutants[i].Status != report.Killed {
		tests = p.suspectTests(i)
	}
	if len(tests) == 0 {
		return "kill-without-attribution"
	}
	for _, t := range tests {
		if why := g.why[id(t)]; why != "" {
			return "test:" + why
		}
		if why := g.why[t.Pkg+"_test."+t.Name]; why != "" {
			return "test:" + why
		}
		if p.mod.suspectTest(t) {
			if g.clockTest(t) {
				return "test:clock"
			}
			return "test:nondeterministic-baseline"
		}
	}
	return "other"
}
