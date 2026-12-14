package mutate

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

type rebuildSite struct {
	file string
	site engine.Site
}

func (p *pkgRun) constOps() bool {
	o := p.opts.ops
	return o[engine.Arith] || o[engine.ArithFlip] || o[engine.NumbersIncrementer] || o[engine.NumbersDecrementer]
}

func (p *pkgRun) rebuildSites() ([]rebuildSite, map[string][]byte, error) {
	if !p.constOps() || !p.hasTests || !p.tester {
		return nil, nil, nil
	}
	if p.constLoaded {
		return p.constSites, p.constSrcs, nil
	}
	return p.scanConsts()
}

func (p *pkgRun) hasConstSites() bool {
	if !p.constOps() || !p.hasTests {
		return false
	}
	sites, _, err := p.scanConsts()
	return err == nil && len(sites) > 0
}

func (p *pkgRun) scanConsts() ([]rebuildSite, map[string][]byte, error) {
	srcs, err := p.readSources()
	if err != nil {
		return nil, nil, err
	}
	typed, err := p.typeCheck(srcs)
	if err != nil {
		return nil, nil, err
	}
	var out []rebuildSite
	for _, name := range p.pkg.GoFiles {
		file := typed.Files[name]
		if file == nil {
			continue
		}
		if p.opts.ops[engine.Arith] || p.opts.ops[engine.ArithFlip] {
			for _, s := range engine.ConstArith(typed.Fset, srcs[name], file, typed) {
				out = append(out, rebuildSite{file: name, site: s})
			}
		}
		for _, s := range engine.ConstNumbers(typed.Fset, srcs[name], file, name, typed, p.opts.ops) {
			out = append(out, rebuildSite{file: name, site: s})
		}
	}
	p.constSites, p.constSrcs, p.constLoaded = out, srcs, true
	return out, srcs, nil
}

func (p *pkgRun) rebuildTimeout() time.Duration {
	var elapsed time.Duration
	for _, in := range p.infos {
		elapsed += in.Proc
	}
	return max(p.opts.MinTimeout, time.Duration(p.opts.TimeoutFactor*float64(elapsed))) + p.overhead
}

func (p *pkgRun) rebuildMutants(ctx context.Context) error {
	sites, srcs, err := p.rebuildSites()
	if err != nil || len(sites) == 0 {
		return err
	}
	if p.untimed {
		if p.opts.pastDeadline() {
			return nil
		}
		if err := p.ensureOwn(ctx); err != nil {
			return err
		}
	}
	results := make([]*report.Mutant, len(sites))
	errs := make([]error, len(sites))
	parallel(p.opts.Jobs, len(sites), func(i int) {
		results[i], errs[i] = p.rebuildOne(ctx, i, sites[i], srcs[sites[i].file])
	})
	for i, m := range results {
		if errs[i] != nil {
			return errs[i]
		}
		if m == nil {
			p.dropped++
			p.droppedAt = append(p.droppedAt, report.DroppedSite{File: p.rel(filepath.Join(p.pkg.Dir, sites[i].file)), Line: sites[i].site.Line, Column: sites[i].site.Col, Operator: sites[i].site.Operator, Original: sites[i].site.Original, Replacement: sites[i].site.Replacement})
			continue
		}
		m.ID = p.mod.nextID
		p.mod.nextID++
		p.mutants = append(p.mutants, *m)
		p.result.Mutants++
		p.result.Rebuilt++
		switch m.Status {
		case report.Killed:
			p.result.Killed++
		case report.Survived:
			p.result.Survived++
		case report.TimedOut:
			p.result.TimedOut++
		case report.Unstable:
			p.result.Unstable++
		case report.Nondeterministic:
			p.result.Nondeterministic++
		}
	}
	return nil
}

func (p *pkgRun) rebuildOne(ctx context.Context, i int, rs rebuildSite, src []byte) (*report.Mutant, error) {
	dir := filepath.Join(p.tmp, "rebuild", strconv.Itoa(i))
	dst := filepath.Join(dir, rs.file)
	if err := engine.WriteFile(dst, applyReal(src, rs.site.Real)); err != nil {
		return nil, err
	}
	overlay, err := engine.WriteOverlay(filepath.Join(dir, "overlay.json"), map[string]string{filepath.Join(p.pkg.Dir, rs.file): dst})
	if err != nil {
		return nil, err
	}
	binary := filepath.Join(dir, engine.TestBinaryName(p.pkg.ImportPath))
	_, reason, err := goTestBuild(ctx, p.pkg.Dir, childEnv(p.opts.Env), binary, p.opts.tagArgs("-overlay", overlay)...)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, nil
	}
	det, risky := p.splitRisky()
	args := []string{"-test.count=1", "-test.failfast"}
	if len(risky) > 0 {
		if len(det) == 0 {
			return p.rebuilt(rs, report.Nondeterministic, risky, 0), nil
		}
		args = append(args, "-test.run", quoteNames(det))
	}
	run := func() (cmdResult, error) {
		res := runBinaryLimited(ctx, p.pkg.Dir, childEnv(p.opts.Env), p.rebuildTimeout(), p.residentLimit(), binary, args...)
		return res, res.Err
	}
	res, err := run()
	if err != nil {
		return nil, err
	}
	status := report.Survived
	switch {
	case res.TimedOut:
		status = report.TimedOut
	case res.Failed:
		status = report.Killed
	}
	wall := res.Wall
	if p.opts.Recheck != RecheckOff && (status == report.Killed || status == report.Survived) {
		again, err := run()
		if err != nil {
			return nil, err
		}
		wall += again.Wall
		if again.Failed != res.Failed || again.TimedOut {
			status = report.Unstable
		}
	}
	if status == report.Survived && len(risky) > 0 {
		status = report.Nondeterministic
	}
	return p.rebuilt(rs, status, risky, wall), nil
}

func (p *pkgRun) splitRisky() (det, risky []string) {
	for _, in := range p.infos {
		if p.opts.Verdict != VerdictVotes && p.mod.volatileTest(testID{Pkg: p.pkg.ImportPath, Name: in.Name}) {
			risky = append(risky, in.Name)
		} else {
			det = append(det, in.Name)
		}
	}
	return det, risky
}

func (p *pkgRun) rebuilt(rs rebuildSite, status report.Status, risky []string, wall time.Duration) *report.Mutant {
	site := rs.site
	m := &report.Mutant{
		Package:     p.pkg.ImportPath,
		Key:         constKey(p.pkg.ImportPath, rs.file, site),
		Function:    fmt.Sprintf("const %s", site.Original),
		File:        p.rel(filepath.Join(p.pkg.Dir, rs.file)),
		Line:        site.Line,
		Column:      site.Col,
		Status:      status,
		Operator:    site.Operator,
		Original:    site.Original,
		Replacement: site.Replacement,
		RunMS:       ms(wall),
	}
	if status == report.Nondeterministic {
		m.NondeterministicBy = risky
	}
	return m
}
