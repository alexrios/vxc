package mutate

import "context"

var lazyTiming = true

func (p *pkgRun) defersTiming() bool {
	o := p.opts
	return lazyTiming && o.budgeted() && o.Selection == "cover" && o.CacheDir == "" && !o.Prune && !o.Serial && !o.EachBuild && len(p.infos) > 0
}

func (m *modRun) ensureTimed(ctx context.Context, p *pkgRun) error {
	if m.opts.pastDeadline() {
		return nil
	}
	owners := map[string]bool{}
	for _, ids := range p.covering {
		for _, id := range ids {
			owners[id.Pkg] = true
		}
	}
	if err := p.ensureOwn(ctx); err != nil {
		return err
	}
	for _, q := range m.pkgs {
		if owners[q.pkg.ImportPath] {
			if err := q.ensureOwn(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *pkgRun) ensureOwn(ctx context.Context) error {
	if !p.untimed {
		return nil
	}
	p.untimed = false
	if p.mod != nil && p.mod.timer != nil {
		return p.mod.timer(ctx, p)
	}
	return p.measureTiming(ctx)
}
