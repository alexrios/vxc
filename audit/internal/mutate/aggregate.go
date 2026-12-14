package mutate

import (
	"sort"

	"github.com/versatile-sh/vxc/audit/report"
)

func (m *modRun) aggregate() {
	covers := map[testID]int{}
	kills := map[testID]int{}
	unique := map[testID]int{}
	killedWith := map[testID]map[testID]bool{}
	for _, o := range m.pkgs {
		for _, mu := range o.mutants {
			for _, t := range parseTests(o.pkg.ImportPath, mu.Covering) {
				covers[t]++
			}
			killers := parseTests(o.pkg.ImportPath, mu.KilledBy)
			for _, t := range killers {
				kills[t]++
				if killedWith[t] == nil {
					killedWith[t] = map[testID]bool{}
				}
				if len(killers) == 1 {
					unique[t]++
					continue
				}
				for _, other := range killers {
					if other != t {
						killedWith[t][other] = true
					}
				}
			}
		}
	}
	for _, p := range m.pkgs {
		for _, in := range p.infos {
			id := testID{Pkg: p.pkg.ImportPath, Name: in.Name}
			p.tests = append(p.tests, report.TestResult{
				Package:     id.Pkg,
				Name:        id.Name,
				WallMS:      ms(in.Proc),
				IsolatedMS:  ms(in.Wall),
				Covers:      covers[id],
				Kills:       kills[id],
				UniqueKills: unique[id],
			})
		}
	}
	if m.opts.Matrix && !m.opts.Prune {
		m.findCandidates(killedWith)
	}
}

func (m *modRun) findCandidates(others map[testID]map[testID]bool) {
	for _, p := range m.pkgs {
		for _, t := range p.tests {
			id := testID{Pkg: t.Package, Name: t.Name}
			switch {
			case t.Covers == 0:
			case t.Kills == 0:
				m.candidates = append(m.candidates, candidate(t, nil, "kills no mutant"))
			case t.UniqueKills == 0:
				subsumed := displayTests(t.Package, sortedIDs(others[id]))
				m.candidates = append(m.candidates, candidate(t, subsumed, "every mutant it kills is killed by another test"))
			}
		}
	}
	sort.SliceStable(m.candidates, func(i, j int) bool { return m.candidates[i].WallMS > m.candidates[j].WallMS })
}

func candidate(t report.TestResult, subsumed []string, reason string) report.DeletionCandidate {
	return report.DeletionCandidate{
		Package:  t.Package,
		Test:     t.Name,
		WallMS:   t.WallMS,
		Kills:    t.Kills,
		Subsumed: subsumed,
		Reason:   reason,
	}
}
