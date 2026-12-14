package mutate

import "context"

// overlaps reports whether packages may be mutated while others are still prepared; it is off by default because the first ready package is
// not the cheapest one, so it starts first, takes the budget of the run and the packages the cost order would reach never run.
func (m *modRun) overlaps() bool {
	o := m.opts
	return o.OverlapPrep && o.budgeted() && o.Selection == "cover" && o.CacheDir == "" && !o.Prune && !o.Serial && !o.EachBuild && !o.ListOnly && m.testScope == nil
}

type overlapRun struct {
	need     map[*pkgRun][]*pkgRun
	tiers    map[*pkgRun]int
	prepared map[*pkgRun]bool
	pending  []*pkgRun
	mutate   func(ctx context.Context, p *pkgRun, remaining int) error
}

func (m *modRun) runOverlapped(ctx context.Context) error {
	m.settleCached()
	var testers, runnable []*pkgRun
	for _, p := range m.pkgs {
		if p.tester {
			testers = append(testers, p)
		}
		if len(p.sites) > 0 {
			runnable = append(runnable, p)
		}
	}
	linked := make([]map[string]bool, len(testers))
	known := make([]bool, len(testers))
	parallel(cpuCount(), len(testers), func(i int) {
		linked[i], known[i] = testers[i].linkedPackages(ctx)
	})
	reach := map[*pkgRun]map[string]bool{}
	for i, q := range testers {
		if known[i] {
			reach[q] = linked[i]
		}
	}
	o := &overlapRun{
		need:     coveringTesters(runnable, testers, reach),
		tiers:    map[*pkgRun]int{},
		prepared: map[*pkgRun]bool{},
		pending:  runnable,
		mutate:   m.mutatePackage,
	}
	for _, p := range runnable {
		o.tiers[p] = p.changeTier()
	}
	if err := o.pump(ctx); err != nil {
		return err
	}
	err := m.buildAndBaseline(ctx, func(p *pkgRun) error {
		o.prepared[p] = true
		return o.pump(ctx)
	})
	if err != nil {
		return err
	}
	for _, p := range m.pkgs {
		p.coverageDone = true
	}
	return m.conclude(ctx, runnable)
}

func coveringTesters(pkgs, testers []*pkgRun, reach map[*pkgRun]map[string]bool) map[*pkgRun][]*pkgRun {
	need := map[*pkgRun][]*pkgRun{}
	for _, p := range pkgs {
		for _, q := range testers {
			linked, known := reach[q]
			if q == p || !known || linked[p.pkg.ImportPath] {
				need[p] = append(need[p], q)
			}
		}
	}
	return need
}

func (p *pkgRun) changeTier() int {
	if p.mod == nil || p.mod.changes == nil {
		return 0
	}
	for i := range p.sites {
		if p.isChanged(i) {
			return 1
		}
	}
	return 0
}

func (o *overlapRun) ready(p *pkgRun) bool {
	for _, q := range o.need[p] {
		if !o.prepared[q] {
			return false
		}
	}
	return true
}

func (o *overlapRun) next() int {
	top := 0
	for _, p := range o.pending {
		top = max(top, o.tiers[p])
	}
	best := -1
	for i, p := range o.pending {
		if o.tiers[p] != top || !o.ready(p) {
			continue
		}
		if best < 0 || p.prepCost() < o.pending[best].prepCost() {
			best = i
		}
	}
	return best
}

func (o *overlapRun) pump(ctx context.Context) error {
	for {
		i := o.next()
		if i < 0 {
			return nil
		}
		p, remaining := o.pending[i], len(o.pending)
		o.pending = append(o.pending[:i:i], o.pending[i+1:]...)
		if err := o.mutate(ctx, p, remaining); err != nil {
			return err
		}
	}
}
