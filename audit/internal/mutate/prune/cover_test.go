package prune

import (
	"maps"
	"math/rand"
	"slices"
	"strconv"
	"testing"
)

func TestCoverSetIsDeterministicAndMinimal(t *testing.T) {
	killedBy := map[string][]string{
		"m1": {"A", "B", "E"},
		"m2": {"A", "C", "E"},
		"m3": {"A", "D"},
	}
	wall := map[string]int64{"A": 10, "B": 1, "C": 1, "D": 1, "E": 2}
	want := []string{"B", "C", "D"}
	for range 20 {
		if got := CoverSet(killedBy, wall); !slices.Equal(got, want) {
			t.Fatalf("coverSet = %v, want %v", got, want)
		}
	}
}

func TestCoverSetCoversWithoutRedundancy(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for range 200 {
		killedBy, wall := randomMatrix(rng)
		kept := CoverSet(killedBy, wall)
		if !slices.Equal(kept, CoverSet(killedBy, wall)) {
			t.Fatalf("not deterministic: %v", killedBy)
		}
		for m := range killedBy {
			if len(killedBy[m]) > 0 && !intersects(kept, killedBy[m]) {
				t.Fatalf("mutant %s uncovered by %v in %v", m, kept, killedBy)
			}
		}
		for _, drop := range kept {
			rest := slices.DeleteFunc(slices.Clone(kept), func(n string) bool { return n == drop })
			if coversAll(killedBy, rest) {
				t.Fatalf("%s is redundant in %v for %v", drop, kept, killedBy)
			}
		}
	}
}

func randomMatrix(rng *rand.Rand) (map[string][]string, map[string]int64) {
	killedBy := map[string][]string{}
	wall := map[string]int64{}
	tests := []string{"T0", "T1", "T2", "T3", "T4", "T5"}
	for _, n := range tests {
		wall[n] = int64(rng.Intn(20))
	}
	for i := range 3 + rng.Intn(8) {
		var ts []string
		for _, n := range tests {
			if rng.Intn(3) == 0 {
				ts = append(ts, n)
			}
		}
		if len(ts) > 0 {
			killedBy["m"+strconv.Itoa(i)] = ts
		}
	}
	return killedBy, wall
}

func intersects(a, b []string) bool {
	return slices.ContainsFunc(a, func(n string) bool { return slices.Contains(b, n) })
}

func coversAll(killedBy map[string][]string, kept []string) bool {
	for m := range maps.Keys(killedBy) {
		if !intersects(kept, killedBy[m]) {
			return false
		}
	}
	return true
}
