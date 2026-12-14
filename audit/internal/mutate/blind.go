package mutate

import (
	"context"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

func (p *pkgRun) probeBlind(ctx context.Context) error {
	if len(p.blind) == 0 || p.opts.Recheck == RecheckOff {
		return nil
	}
	control := -1
	for i := range p.mutants {
		if p.hit[i] || p.mutants[i].Status != report.NotCovered || p.holdVerify(i, p.blind) {
			continue
		}
		r := p.runTask(ctx, task{mutant: i, tests: p.blind})
		p.charge(i, ms(r.wall), 1)
		if r.err != nil {
			return r.err
		}
		if !r.killed && !r.timedOut {
			continue
		}
		if control < 0 {
			control = p.blindControl(ctx)
		}
		p.result.Revoted++
		final := report.Nondeterministic
		if control == 1 && r.killed {
			again := p.runTask(ctx, task{mutant: i, tests: p.blind})
			p.charge(i, ms(again.wall), 1)
			if again.err != nil {
				return again.err
			}
			if again.killed {
				final = report.Killed
				p.markSolo(i)
				p.mutants[i].KilledBy = displayTests(p.pkg.ImportPath, r.killers)
			}
		}
		if final == report.Nondeterministic {
			p.mutants[i].NondeterministicBy = displayTests(p.pkg.ImportPath, p.blind)
		}
		p.reclassify(i, final)
	}
	return nil
}

func (p *pkgRun) blindControl(ctx context.Context) int {
	for _, st := range p.mod.stages(p.blind) {
		args := []string{"-test.count=1", "-test.failfast", "-test.run", quoteNames(st.names)}
		res := runBinaryLimited(ctx, st.pkg.pkg.Dir, childEnv(p.opts.Env, engine.MutantEnv+"=0"), p.mod.timeout(st), p.residentLimit(), st.pkg.mutBinary, args...)
		if res.Err != nil || res.Failed || res.TimedOut {
			return 0
		}
	}
	return 1
}
