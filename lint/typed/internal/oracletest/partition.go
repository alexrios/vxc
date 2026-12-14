package oracletest

import (
	"cmp"
	"maps"
	"slices"
	"sync"
)

// Parts is the number of top-level tests each oracle test is split into.
const Parts = 4

// Coverage tells a parent test whether every subtest of a key ran in this process.
type Coverage struct {
	mu      sync.Mutex
	listed  bool
	planned map[string]int
	started map[string]int
}

// List records that the parent enumerated its subtests.
func (c *Coverage) List() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.listed = true
}

// Plan counts one subtest of key the parent will start.
func (c *Coverage) Plan(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.planned == nil {
		c.planned = map[string]int{}
	}
	c.planned[key]++
}

// Start counts one subtest of key that ran in this process.
func (c *Coverage) Start(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.started == nil {
		c.started = map[string]int{}
	}
	c.started[key]++
}

// Whole reports whether the parent listed its subtests and every planned one of key ran.
func (c *Coverage) Whole(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.listed && c.planned[key] == c.started[key]
}

// CheckParts assigns each check to one of parts parts, heaviest first, so the fixtures of a check stay together.
func CheckParts(fs []Fixture, parts int) map[string]int {
	leaves := map[string]int{}
	for _, f := range fs {
		leaves[f.Check]++
	}
	checks := slices.Sorted(maps.Keys(leaves))
	slices.SortStableFunc(checks, func(a, b string) int { return cmp.Compare(leaves[b], leaves[a]) })
	load := make([]int, parts)
	out := map[string]int{}
	for _, c := range checks {
		best := 0
		for i := range load {
			if load[i] < load[best] {
				best = i
			}
		}
		load[best] += leaves[c]
		out[c] = best
	}
	return out
}
