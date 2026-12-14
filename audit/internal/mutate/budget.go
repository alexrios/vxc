package mutate

import (
	"context"
	"path/filepath"
	"sort"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

type costed struct {
	changed bool
	cost    time.Duration
}

func orderByValue(items []costed) []int {
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := items[order[a]], items[order[b]]
		if x.changed != y.changed {
			return x.changed
		}
		return x.cost < y.cost
	})
	return order
}

func fitsBudget(now, deadline time.Time, cost time.Duration) bool {
	return deadline.IsZero() || !now.Add(cost).After(deadline)
}

func (o Options) budgeted() bool {
	return !o.Deadline.IsZero()
}

func (o Options) pastDeadline() bool {
	return o.budgeted() && !o.Clock.Now().Before(o.Deadline)
}

func fairSlice(now, deadline time.Time, packages int) time.Time {
	if deadline.IsZero() || packages < 2 || !now.Before(deadline) {
		return deadline
	}
	return now.Add(deadline.Sub(now) / time.Duration(packages))
}

func (p *pkgRun) taskCost(t task) time.Duration {
	cost := p.overhead
	for _, id := range t.tests {
		cost += p.mod.walls[id]
	}
	switch {
	case p.opts.Recheck == RecheckOff:
	case p.anySuspect(t.tests):
		cost *= survivorVotes
	case p.opts.Recheck == RecheckTargeted:
	default:
		cost *= 2
	}
	return cost
}

func (p *pkgRun) isChanged(i int) bool {
	if p.mod.changes == nil {
		return false
	}
	s := p.sites[i]
	return p.mod.changes.touches(p.rel(filepath.Join(p.pkg.Dir, s.File)), s.Line, s.EndLine)
}

func (p *pkgRun) orderTasks(tasks []task) []task {
	if !p.opts.budgeted() {
		return tasks
	}
	items := make([]costed, len(tasks))
	for i, t := range tasks {
		items[i] = costed{changed: p.isChanged(t.mutant), cost: p.taskCost(t)}
	}
	out := make([]task, len(tasks))
	for k, i := range orderByValue(items) {
		out[k] = tasks[i]
	}
	return out
}

func (p *pkgRun) holdsBack(ctx context.Context, t task) bool {
	if ctx.Err() != nil {
		return true
	}
	cost := p.taskCost(t)
	now := p.opts.Clock.Now()
	if !fitsBudget(now, p.opts.Deadline, cost) {
		return true
	}
	if !p.slice.IsZero() && p.admitted.Add(1) > 1 && !fitsBudget(now, p.slice, cost) {
		return true
	}
	return false
}

func (m *modRun) packagesByCost() []*pkgRun {
	out := append([]*pkgRun(nil), m.pkgs...)
	if !m.opts.budgeted() {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].prepCost() < out[j].prepCost() })
	return out
}

func (p *pkgRun) prepCost() time.Duration {
	total := p.overhead
	for _, in := range p.infos {
		total += in.Wall
	}
	return total
}

func markUnrun(out *report.Mutation, budget time.Duration, cut int, partial bool) {
	skipped := cut
	for i := range out.Mutants {
		if out.Mutants[i].Status == "" {
			out.Mutants[i].Status = report.Skipped
			skipped++
		}
	}
	unverified := 0
	for i := range out.Mutants {
		if out.Mutants[i].Status == report.Unverified {
			unverified++
		}
	}
	out.Budget = &report.BudgetStats{
		Unverified: unverified,
		BudgetMS:   budget.Milliseconds(),
		Planned:    len(out.Mutants),
		Skipped:    skipped,
		Partial:    partial || skipped > 0,
	}
	out.Budget.Run = out.Budget.Planned - skipped - unverified
}
