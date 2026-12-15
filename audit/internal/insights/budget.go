package insights

import (
	"cmp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// Pick is one test chosen by the budget, with the mutants it kills that no earlier pick killed.
type Pick struct {
	Package  string `json:"package"`
	Name     string `json:"name"`
	WallMS   int64  `json:"wall_ms"`
	NewKills int    `json:"new_kills"`
}

// CurvePoint is the share of the full suite's kills kept after running the best tests first, up to WallMS.
type CurvePoint struct {
	Tests   int     `json:"tests"`
	WallMS  int64   `json:"wall_ms"`
	Killed  int     `json:"killed"`
	Percent float64 `json:"percent"`
}

// Budget is the subset of tests that fits the time budget, and the curve of kills against time for the full greedy order.
type Budget struct {
	BudgetMS   int64        `json:"budget_ms"`
	SuiteMS    int64        `json:"suite_ms"`
	Universe   int          `json:"mutants_killed_by_suite"`
	Selected   []Pick       `json:"selected"`
	SelectedMS int64        `json:"selected_ms"`
	Killed     int          `json:"killed"`
	Percent    float64      `json:"percent"`
	Curve      []CurvePoint `json:"curve"`
}

type candidate struct {
	pkg   string
	name  string
	wall  int64
	kills []int
}

// PlanBudget greedily picks, by new kills per millisecond, the tests that fit budgetMS and the kill curve of the whole greedy order.
func PlanBudget(mutants []report.Mutant, tests []report.TestResult, budgetMS int64) Budget {
	cands, universe := coverage(mutants, tests)
	killers := killersOf(cands, universe)
	selected := greedy(cands, killers, budgetMS)
	b := Budget{BudgetMS: budgetMS, SuiteMS: SuiteWallMS(tests), Universe: universe, Selected: selected}
	for _, p := range selected {
		b.SelectedMS += p.WallMS
		b.Killed += p.NewKills
	}
	b.Percent = percentOf(b.Killed, universe)
	b.Curve = curve(greedy(cands, killers, -1), universe)
	return b
}

// SuiteWallMS is the summed wall of every test in tests, the basis of a percent budget.
func SuiteWallMS(tests []report.TestResult) int64 {
	var total int64
	for _, t := range tests {
		total += t.WallMS
	}
	return total
}

func coverage(mutants []report.Mutant, tests []report.TestResult) ([]candidate, int) {
	sorted := slices.Clone(tests)
	slices.SortFunc(sorted, func(a, b report.TestResult) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name))
	})
	cands := make([]candidate, len(sorted))
	index := map[Key]int{}
	for i, t := range sorted {
		cands[i] = candidate{pkg: t.Package, name: t.Name, wall: t.WallMS}
		index[Key{t.Package, t.Name}] = i
	}
	universe := 0
	for _, m := range mutants {
		if len(m.KilledBy) == 0 {
			continue
		}
		for _, e := range m.KilledBy {
			i, ok := index[resolveKiller(m.Package, e)]
			if !ok {
				continue
			}
			if k := cands[i].kills; len(k) == 0 || k[len(k)-1] != universe {
				cands[i].kills = append(k, universe)
			}
		}
		universe++
	}
	return cands, universe
}

func resolveKiller(owner, entry string) Key {
	if i := strings.LastIndex(entry, "."); i >= 0 {
		return Key{entry[:i], entry[i+1:]}
	}
	return Key{owner, entry}
}

func killersOf(cands []candidate, universe int) [][]int {
	counts, total := make([]int, universe), 0
	for _, c := range cands {
		total += len(c.kills)
		for _, m := range c.kills {
			counts[m]++
		}
	}
	out, free := make([][]int, universe), make([]int, total)
	for m, n := range counts {
		out[m], free = free[:0:n], free[n:]
	}
	for i, c := range cands {
		for _, m := range c.kills {
			out[m] = append(out[m], i)
		}
	}
	return out
}

func greedy(cands []candidate, killers [][]int, budgetMS int64) []Pick {
	covered := make([]bool, len(killers))
	fresh := make([]int, len(cands))
	for i, c := range cands {
		fresh[i] = len(c.kills)
	}
	var picks []Pick
	var spent int64
	for {
		best, bestScore, bestNew := -1, -1.0, 0
		for i, c := range cands {
			added := fresh[i]
			if added == 0 || (budgetMS >= 0 && spent+c.wall > budgetMS) {
				continue
			}
			if score := float64(added) / float64(max(c.wall, 1)); score > bestScore {
				best, bestScore, bestNew = i, score, added
			}
		}
		if best < 0 {
			return picks
		}
		c := cands[best]
		spent += c.wall
		for _, m := range c.kills {
			if covered[m] {
				continue
			}
			covered[m] = true
			for _, i := range killers[m] {
				fresh[i]--
			}
		}
		picks = append(picks, Pick{Package: c.pkg, Name: c.name, WallMS: c.wall, NewKills: bestNew})
	}
}

func curve(order []Pick, universe int) []CurvePoint {
	points := []CurvePoint{{}}
	var wall int64
	killed := 0
	for i, p := range order {
		wall += p.WallMS
		killed += p.NewKills
		points = append(points, CurvePoint{Tests: i + 1, WallMS: wall, Killed: killed, Percent: percentOf(killed, universe)})
	}
	return points
}

func percentOf(killed, universe int) float64 {
	if universe == 0 {
		return 0
	}
	return float64(killed) / float64(universe) * 100
}
