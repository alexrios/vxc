package prune

import (
	"maps"
	"slices"
	"sort"
)

// CoverSet picks a small, deterministic set of tests that together kill every killed mutant.
func CoverSet(killedBy map[string][]string, wall map[string]int64) []string {
	return SeededCover(killedBy, wall, nil)
}

// SeededCover is CoverSet starting from the pinned tests in seed, which are never dropped.
func SeededCover(killedBy map[string][]string, wall map[string]int64, seed []string) []string {
	byTest := map[string]map[string]bool{}
	uncovered := map[string]bool{}
	for mutant, tests := range killedBy {
		for _, t := range tests {
			if byTest[t] == nil {
				byTest[t] = map[string]bool{}
			}
			byTest[t][mutant] = true
			uncovered[mutant] = true
		}
	}
	pinned := map[string]bool{}
	var chosen []string
	for _, t := range seed {
		pinned[t] = true
		chosen = append(chosen, t)
		for m := range byTest[t] {
			delete(uncovered, m)
		}
	}
	names := slices.Sorted(maps.Keys(byTest))
	for len(uncovered) > 0 {
		best, bestNew := "", 0
		for _, t := range names {
			if pinned[t] {
				continue
			}
			n := 0
			for m := range byTest[t] {
				if uncovered[m] {
					n++
				}
			}
			if n > 0 && (best == "" || n*weight(wall, best) > bestNew*weight(wall, t)) {
				best, bestNew = t, n
			}
		}
		chosen = append(chosen, best)
		for m := range byTest[best] {
			delete(uncovered, m)
		}
	}
	return dropRedundant(chosen, byTest, wall, pinned)
}

func weight(wall map[string]int64, name string) int {
	return int(max(wall[name], 1))
}

func dropRedundant(chosen []string, byTest map[string]map[string]bool, wall map[string]int64, pinned map[string]bool) []string {
	count := map[string]int{}
	for _, t := range chosen {
		for m := range byTest[t] {
			count[m]++
		}
	}
	order := slices.Clone(chosen)
	sort.Slice(order, func(i, j int) bool {
		if wall[order[i]] != wall[order[j]] {
			return wall[order[i]] > wall[order[j]]
		}
		return order[i] > order[j]
	})
	dropped := map[string]bool{}
	for _, t := range order {
		if !pinned[t] && redundant(byTest[t], count) {
			dropped[t] = true
			for m := range byTest[t] {
				count[m]--
			}
		}
	}
	var kept []string
	for _, t := range chosen {
		if !dropped[t] {
			kept = append(kept, t)
		}
	}
	slices.Sort(kept)
	return kept
}

func redundant(mutants map[string]bool, count map[string]int) bool {
	for m := range mutants {
		if count[m] < 2 {
			return false
		}
	}
	return true
}
