package shard

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Unit is one piece of work to place on a shard; Cost is its expected milliseconds and Known is false when no run of it was recorded.
type Unit struct {
	Key   string
	Cost  int64
	Known bool
}

// Assignment is the shard each unit runs on and the load of every shard.
type Assignment struct {
	Owner  map[string]int
	Loads  []int64
	Digest string
}

// Assign places units, longest first, on the lightest of count shards. Units with no recorded cost count as the mean of the known ones.
// The result depends only on the set of units and their costs, never on their order; Digest names that set so shards can prove they planned from the same inputs.
func Assign(units []Unit, count int) Assignment {
	filled := fill(units)
	sort.Slice(filled, func(i, j int) bool {
		if filled[i].Cost != filled[j].Cost {
			return filled[i].Cost > filled[j].Cost
		}
		return filled[i].Key < filled[j].Key
	})
	a := Assignment{Owner: make(map[string]int, len(filled)), Loads: make([]int64, max(count, 1))}
	for _, u := range filled {
		best := 0
		for i, l := range a.Loads {
			if l < a.Loads[best] {
				best = i
			}
		}
		a.Loads[best] += u.Cost
		a.Owner[u.Key] = best
	}
	a.Digest = digest(filled, count)
	return a
}

func fill(units []Unit) []Unit {
	var sum, known int64
	for _, u := range units {
		if u.Known {
			sum += u.Cost
			known++
		}
	}
	mean := int64(1)
	if known > 0 {
		mean = max(1, sum/known)
	}
	out := make([]Unit, len(units))
	for i, u := range units {
		if !u.Known {
			u.Cost = mean
		}
		out[i] = u
	}
	return out
}

func digest(units []Unit, count int) string {
	lines := make([]string, len(units))
	for i, u := range units {
		lines[i] = fmt.Sprintf("%s\x00%d", u.Key, u.Cost)
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\n%s", count, strings.Join(lines, "\n"))))
	return hex.EncodeToString(sum[:8])
}
