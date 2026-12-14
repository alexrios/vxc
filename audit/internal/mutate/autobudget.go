package mutate

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	minBudgetGrace  = time.Second
	maxBudgetGrace  = 15 * time.Second
	budgetGraceDiv  = 20
	prepBudgetShare = 0.5
)

// BudgetGrace is how long after its deadline a budgeted run may still finish the work in flight before it is cancelled.
func BudgetGrace(budget time.Duration) time.Duration {
	return min(max(budget/budgetGraceDiv, minBudgetGrace), maxBudgetGrace)
}

type autoBudget struct {
	mu       sync.Mutex
	opts     Options
	start    time.Time
	sites    int
	applied  bool
	deadline time.Time
}

func newAutoBudget(opts Options) *autoBudget {
	if opts.AutoBudget <= 0 || opts.AutoBudgetOver <= 0 || opts.budgeted() {
		return nil
	}
	return &autoBudget{opts: opts, start: opts.Clock.Now()}
}

func (a *autoBudget) decide(sites int) (time.Time, bool) {
	if a == nil {
		return time.Time{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sites += sites
	if !a.applied && a.sites > a.opts.AutoBudgetOver {
		a.applied = true
		a.deadline = a.start.Add(a.opts.AutoBudget)
		a.opts.prog.note("%d mutants planned, over %d: default budget of %s applies, the report will be partial; pass -budget 0 for the whole run or -budget <duration> to choose", a.sites, a.opts.AutoBudgetOver, a.opts.AutoBudget)
	}
	return a.deadline, a.applied
}

func (a *autoBudget) applyTo(opts Options) Options {
	if a == nil {
		return opts
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.applied {
		opts.Deadline, opts.Budget = a.deadline, a.opts.AutoBudget
	}
	return opts
}

func (m *modRun) bound(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline, ok := m.opts.auto.decide(m.sitesTotal())
	if !ok {
		return ctx, func() {}
	}
	m.opts.Deadline, m.opts.Budget = deadline, m.opts.auto.opts.AutoBudget
	for _, p := range m.pkgs {
		p.opts.Deadline, p.opts.Budget = m.opts.Deadline, m.opts.Budget
	}
	return context.WithDeadline(ctx, deadline.Add(BudgetGrace(m.opts.Budget)))
}

func (m *modRun) prepDeadline() time.Time {
	if !m.opts.budgeted() {
		return time.Time{}
	}
	now := m.opts.Clock.Now()
	if !now.Before(m.opts.Deadline) {
		return now
	}
	return now.Add(time.Duration(prepBudgetShare * float64(m.opts.Deadline.Sub(now))))
}

func (m *modRun) prepExpired(end time.Time) bool {
	return !end.IsZero() && !m.opts.Clock.Now().Before(end)
}

func (p *pkgRun) sourceWeight() int64 {
	var total int64
	for _, names := range [][]string{p.pkg.GoFiles, p.pkg.TestGoFiles, p.pkg.XTestGoFiles} {
		for _, name := range names {
			if info, err := os.Stat(filepath.Join(p.pkg.Dir, name)); err == nil {
				total += info.Size()
			}
		}
	}
	return total
}
