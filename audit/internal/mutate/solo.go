package mutate

import (
	"context"

	"github.com/versatile-sh/vxc/audit/report"
)

func (p *pkgRun) markContended(i int) {
	if p.contended == nil {
		p.contended = map[int]bool{}
	}
	p.contended[i] = true
}

func (p *pkgRun) markSolo(i int) {
	if p.soloKilled == nil {
		p.soloKilled = map[int]bool{}
	}
	p.soloKilled[i] = true
}

func (p *pkgRun) charge(i int, wall int64, runs int) {
	p.mutants[i].RunMS += wall
	p.result.Executions += runs
	p.result.Revotes += runs
	p.result.RevoteMS += wall
}

func (p *pkgRun) verifyContended(ctx context.Context) error {
	standalone := p.standaloneSupersedes()
	for i := range p.mutants {
		if p.hit[i] || standalone[i] || p.voted[i] || !p.contended[i] || p.mutants[i].Status != report.Killed || p.holdVerify(i, nil) {
			continue
		}
		if err := p.verifyKill(ctx, i); err != nil {
			return err
		}
	}
	return nil
}

func (p *pkgRun) verifyKill(ctx context.Context, i int) error {
	p.result.Revoted++
	again := p.rerunClean(ctx, i, p.recheckTasks(i, report.Killed))
	p.charge(i, ms(again.wall), again.runs)
	if again.err != nil {
		return again.err
	}
	if again.killed {
		p.markSolo(i)
		return nil
	}
	full := p.verdictAlone(ctx, i)
	p.charge(i, full.wall, full.runs)
	if full.err != nil {
		return full.err
	}
	m := &p.mutants[i]
	set := map[testID]bool{}
	for _, k := range full.killers {
		set[k] = true
	}
	m.KilledBy = displayTests(p.pkg.ImportPath, full.killers)
	switch full.status {
	case report.Killed:
		p.killedBy[i] = p.killingTests(i, set)
		p.markSolo(i)
	default:
		p.killedBy[i] = nil
		delete(p.contended, i)
		p.reclassify(i, full.status)
	}
	return nil
}
