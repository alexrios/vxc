package mutate

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

const gateRuns = 2

type candidateGroup struct {
	names []string
	ks    []int
}

func (p *pkgRun) unreachedByCandidates(ctx context.Context, idx []int, reach func(k int) map[string]bool) []bool {
	skip := make([]bool, len(idx))
	groups := map[string]*candidateGroup{}
	var order []string
	for k, i := range idx {
		names := p.candidateNames(i, reach(k))
		if len(names) == 0 || p.anyVolatileName(names) {
			continue
		}
		key := strings.Join(names, "\x00")
		if groups[key] == nil {
			groups[key] = &candidateGroup{names: names}
			order = append(order, key)
		}
		groups[key].ks = append(groups[key].ks, k)
	}
	if len(order) == 0 || gateRuns*len(order) > len(idx) {
		return skip
	}
	reached := make([]map[int]bool, len(order))
	p.schedule(len(order), func(g int) bool {
		return p.namesUnsafe(groups[order[g]].names)
	}, func(g int) bool {
		reached[g] = p.combinedCoverage(ctx, g, groups[order[g]].names)
		return false
	})
	for g, key := range order {
		if reached[g] == nil {
			continue
		}
		for _, k := range groups[key].ks {
			if !reached[g][p.sites[idx[k]].ID] {
				skip[k] = true
			}
		}
	}
	return skip
}

func (p *pkgRun) anyVolatileName(names []string) bool {
	for _, n := range names {
		id := testID{Pkg: p.pkg.ImportPath, Name: n}
		if p.mod.suspectTest(id) || p.mod.riskyTest(id) || p.mod.clockTest(id) {
			return true
		}
	}
	return false
}

func (p *pkgRun) namesUnsafe(names []string) bool {
	for _, n := range names {
		if p.mod.unsafe[testID{Pkg: p.pkg.ImportPath, Name: n}] {
			return true
		}
	}
	return false
}

func (p *pkgRun) combinedCoverage(ctx context.Context, g int, names []string) map[int]bool {
	reached := map[int]bool{}
	for r := range gateRuns {
		profile := filepath.Join(p.tmp, fmt.Sprintf("gate-%d-%d.out", g, r))
		res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env), baselineTimeout, p.coverBinary(),
			"-test.run", quoteNames(names), "-test.count=1", "-test.coverprofile="+profile)
		if res.Err != nil || res.Failed || res.TimedOut {
			return nil
		}
		blocks, err := p.readCover(profile)
		if err != nil {
			return nil
		}
		for sid := range p.coveredSites(blocks) {
			reached[sid] = true
		}
	}
	return reached
}
