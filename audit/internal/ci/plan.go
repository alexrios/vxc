package ci

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

// Mode is how much of the suite a plan runs.
type Mode string

// The modes of a plan, from the least to the most tests run.
const (
	ModeNone     Mode = "none"
	ModeSelected Mode = "selected"
	ModePackages Mode = "packages"
	ModeFull     Mode = "full"
)

const (
	mapFile        = "map.json"
	policyMinSaved = 300
)

// Target is one package to test; Tests is empty for the whole package.
type Target struct {
	Package string   `json:"package"`
	Tests   []string `json:"tests,omitempty"`
}

// Plan is the tests a diff can affect and the reason that mode was chosen.
type Plan struct {
	Base     string   `json:"base"`
	Mode     Mode     `json:"mode"`
	Reason   string   `json:"reason"`
	Files    []string `json:"changed_files"`
	Targets  []Target `json:"targets"`
	Selected int      `json:"selected_tests,omitempty"`
	Total    int      `json:"total_tests,omitempty"`
	Packages int      `json:"tested_packages"`
	PlanMS   int64    `json:"plan_ms"`
	Fast     bool     `json:"fast,omitempty"`
}

// MapPath is where the test impact map of a cache directory lives.
func MapPath(cacheDir string) string { return filepath.Join(cacheDir, mapFile) }

// MakePlan decides which tests to run for the changes since opts.Base, from the impact map in the cache when there is one.
func MakePlan(ctx context.Context, opts Options, lst *listing) (Plan, error) {
	start := opts.Now()
	pkgs := lst.tested
	plan := Plan{Base: opts.Base, Packages: len(pkgs), Targets: []Target{}, Files: []string{}}
	all := func(reason string) Plan {
		plan.Mode, plan.Reason = ModeFull, reason
		for _, p := range pkgs {
			plan.Targets = append(plan.Targets, Target{Package: p.ImportPath})
		}
		plan.PlanMS = opts.Now().Sub(start).Milliseconds()
		return plan
	}
	for _, p := range pkgs {
		if p.Error != nil && p.Dir == "" {
			return all("the packages do not load: " + p.ImportPath), nil
		}
	}
	if opts.Full || opts.Base == "" {
		return all("whole suite requested"), nil
	}
	if _, err := goGit(ctx, opts, "rev-parse", "--verify", "--quiet", opts.Base+"^{commit}"); err != nil {
		return all("base " + opts.Base + " is not in the checkout"), nil
	}
	m, err := selecttest.Load(MapPath(opts.CacheDir))
	switch {
	case err == nil:
		plan, err = planFromMap(ctx, opts, m, plan, lst, all)
	case errors.Is(err, fs.ErrNotExist):
		plan, err = planFromGraph(ctx, opts, plan, lst, all)
	default:
		opts.logf("impact map unusable: %v", err)
		plan, err = planFromGraph(ctx, opts, plan, lst, all)
	}
	plan = withUnloadable(plan, pkgs)
	plan.PlanMS = opts.Now().Sub(start).Milliseconds()
	return plan, err
}

func withUnloadable(plan Plan, pkgs []golist.Package) Plan {
	if plan.Mode == ModeFull {
		return plan
	}
	have := map[string]bool{}
	for _, t := range plan.Targets {
		have[t.Package] = true
	}
	for _, p := range pkgs {
		if p.Error == nil && !p.Incomplete || have[p.ImportPath] {
			continue
		}
		plan.Targets = append(plan.Targets, Target{Package: p.ImportPath})
		if plan.Mode == ModeNone {
			plan.Mode, plan.Reason = ModePackages, "a package does not load: "+p.ImportPath
		}
	}
	return plan
}

func planFromGraph(ctx context.Context, opts Options, plan Plan, lst *listing, all func(string) Plan) (Plan, error) {
	pkgs := lst.tested
	if err := lst.graph(ctx); err != nil {
		return all("dependency graph unavailable: " + err.Error()), nil
	}
	aff, err := selecttest.AffectedPackages(ctx, opts.Dir, opts.Base, pkgs, lst.reverse)
	if err != nil {
		return Plan{}, err
	}
	plan.Files = aff.Files
	switch {
	case aff.All != "":
		p := all(aff.All)
		p.Files = aff.Files
		return p, nil
	case len(aff.Packages) == 0:
		plan.Mode, plan.Reason = ModeNone, "no package with tests depends on the change"
	case len(aff.Packages) == len(pkgs):
		p := all("the change reaches every tested package")
		p.Files = aff.Files
		return p, nil
	default:
		plan.Mode, plan.Reason = ModePackages, fmt.Sprintf("%d of %d tested packages depend on the change", len(aff.Packages), len(pkgs))
		for _, path := range aff.Packages {
			plan.Targets = append(plan.Targets, Target{Package: path})
		}
	}
	return plan, nil
}

func planFromMap(ctx context.Context, opts Options, m selecttest.Map, plan Plan, lst *listing, all func(string) Plan) (Plan, error) {
	res, err := selecttest.SelectWith(ctx, opts.Dir, m, opts.Base, opts.Patterns, selecttest.Levers{})
	if err != nil {
		return planFromGraph(ctx, opts, plan, lst, all)
	}
	plan.Selected, plan.Total = res.Selected, res.Total
	cpus := runtime.NumCPU()
	if res.Selected == 0 && len(res.Fresh) == 0 {
		plan.Mode, plan.Reason = ModeNone, "the map shows no test depends on the change"
		return plan, nil
	}
	full, sel := selecttest.Estimate(m, res, cpus)
	switch {
	case opts.Force:
	case selecttest.BestSaving(m, cpus) < max(policyMinSaved, full/10):
		return keepStats(all("selection cannot pay on this suite"), plan), nil
	case res.Selected == res.Total && len(res.Fresh) == 0, full-sel < max(policyMinSaved, full/10):
		return keepStats(all("selection saves too little"), plan), nil
	}
	plan.Mode = ModeSelected
	plan.Reason = fmt.Sprintf("%d of %d tests cover the change; estimated %dms of %dms", res.Selected, res.Total, sel, full)
	plan.Targets = targetsOf(res)
	return plan, nil
}

func keepStats(p, from Plan) Plan {
	p.Selected, p.Total, p.Files = from.Selected, from.Total, from.Files
	return p
}

func targetsOf(res selecttest.Result) []Target {
	byPkg := map[string][]string{}
	for _, c := range res.Tests {
		byPkg[c.Package] = append(byPkg[c.Package], c.Name)
	}
	whole := map[string]bool{}
	for _, p := range res.Fresh {
		whole[p] = true
		delete(byPkg, p)
	}
	var out []Target
	for p := range whole {
		out = append(out, Target{Package: p})
	}
	for p, names := range byPkg {
		sort.Strings(names)
		out = append(out, Target{Package: p, Tests: names})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out
}
