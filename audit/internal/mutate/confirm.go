package mutate

import (
	"context"

	"github.com/versatile-sh/vxc/audit/report"
)

type alone struct {
	status  report.Status
	killers []testID
	wall    int64
	runs    int
	err     error
}

type confirmation struct {
	votes   []report.Status
	killers []testID
	runs    int
	wall    int64
	err     error
}

func (p *pkgRun) confirmTimeouts(ctx context.Context) error {
	standalone := p.standaloneSupersedes()
	for i := range p.mutants {
		if p.hit[i] || p.mutants[i].Status != report.TimedOut || standalone[i] || p.holdVerify(i, nil) {
			continue
		}
		if err := p.applyConfirmation(i, p.confirmVotes(ctx, i)); err != nil {
			return err
		}
	}
	return nil
}

func (p *pkgRun) confirmVotes(ctx context.Context, i int) confirmation {
	var c confirmation
	if !p.contended[i] {
		c.votes = []report.Status{report.TimedOut}
	}
	for len(c.votes) < 3 {
		if len(c.votes) == 2 && c.votes[0] == c.votes[1] {
			break
		}
		a := p.verdictAlone(ctx, i)
		c.runs += a.runs
		c.wall += a.wall
		if a.err != nil {
			c.err = a.err
			return c
		}
		c.votes = append(c.votes, a.status)
		if a.status == report.Killed {
			c.killers = a.killers
		}
		if len(c.votes) == 1 && p.contended[i] && a.status == report.TimedOut {
			c.votes = []report.Status{report.TimedOut, report.TimedOut}
		}
	}
	return c
}

func (p *pkgRun) applyConfirmation(i int, c confirmation) error {
	p.result.Executions += c.runs
	p.result.Revoted++
	p.result.Revotes += c.runs
	p.result.RevoteMS += c.wall
	p.mutants[i].RunMS += c.wall
	if c.err != nil {
		return c.err
	}
	final := majority(c.votes)
	m := &p.mutants[i]
	m.Votes = c.votes
	if final != report.TimedOut {
		p.reclassify(i, final)
	}
	if final == report.Killed && len(c.killers) > 0 {
		m.KilledBy = displayTests(p.pkg.ImportPath, c.killers)
	}
	return nil
}

func majority(votes []report.Status) report.Status {
	count := map[report.Status]int{}
	for _, v := range votes {
		count[v]++
		if count[v]*2 > len(votes) {
			return v
		}
	}
	return report.Unstable
}

func (p *pkgRun) verdictAlone(ctx context.Context, i int) alone {
	out := alone{status: report.Survived}
	set := map[testID]bool{}
	for _, t := range p.tasksFor(i) {
		r := p.runTask(ctx, t)
		out.runs++
		out.wall += ms(r.wall)
		if r.err != nil {
			out.err = r.err
			return out
		}
		for _, k := range r.killers {
			set[k] = true
		}
		switch {
		case r.killed:
			out.status = report.Killed
		case r.timedOut && out.status != report.Killed:
			out.status = report.TimedOut
		}
	}
	out.killers = sortedIDs(set)
	return out
}
