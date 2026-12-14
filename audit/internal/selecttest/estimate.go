package selecttest

import "slices"

const coldFactor = 2

// Estimate predicts the wall of the full suite and of the selected tests from the timings in the map, on cpus parallel packages.
func Estimate(m Map, res Result, cpus int) (fullMS, selectedMS int64) {
	chosen := map[string][]string{}
	for _, c := range res.Tests {
		chosen[c.Package] = append(chosen[c.Package], c.Name)
	}
	var fullCosts, selCosts []int64
	floor := int64(0)
	for i, p := range m.Packages {
		if i == 0 || p.BuildMS < floor {
			floor = p.BuildMS
		}
	}
	for _, p := range m.Packages {
		base := (p.BuildMS - floor) * coldFactor
		full, sel := base, base
		picked := chosen[p.Path]
		for _, t := range p.Tests {
			net := max(t.WallMS-p.StartupMS, 0)
			full += net
			if slices.Contains(picked, t.Name) {
				sel += net
			}
		}
		fullCosts = append(fullCosts, full)
		if len(picked) > 0 || slices.Contains(res.Fresh, p.Path) {
			selCosts = append(selCosts, sel)
		}
	}
	return floor*coldFactor + parallelWall(fullCosts, cpus), floor*coldFactor + parallelWall(selCosts, cpus)
}

func parallelWall(costs []int64, cpus int) int64 {
	var sum, longest int64
	for _, c := range costs {
		sum += c
		longest = max(longest, c)
	}
	return max(sum/int64(max(cpus, 1)), longest)
}

// BestSaving is the most selection could save on the map: the full wall less the wall of the cheapest single package, with no test left in it.
func BestSaving(m Map, cpus int) int64 {
	full, _ := Estimate(m, Result{}, cpus)
	best := full
	for _, p := range m.Packages {
		one := Result{Tests: []Choice{{Package: p.Path, Name: "-"}}}
		if _, sel := Estimate(m, one, cpus); sel < best {
			best = sel
		}
	}
	return full - best
}
