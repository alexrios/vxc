package ci

import (
	"fmt"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/runhistory"
	"github.com/versatile-sh/vxc/audit/internal/shard"
	"github.com/versatile-sh/vxc/audit/report"
)

// CostFunc gives the expected wall time in milliseconds of one test, or of a whole package when name is empty, and false when none was recorded.
type CostFunc func(pkg, name string) (int64, bool)

// ShardSpec is shard Index (1-based) of Count machines and where it takes costs from; Count below 2 means no sharding.
type ShardSpec struct {
	Index int
	Count int
	Cost  CostFunc
}

// On reports whether the spec splits the run.
func (s ShardSpec) On() bool { return s.Count > 1 }

// ParseShard reads "i/N" with 1 <= i <= N.
func ParseShard(s string) (index, count int, err error) {
	return shard.Parse(s)
}

// LoadCosts reads what earlier runs recorded: the history file when one is given, then the per-test baseline and the per-package walls of cacheDir.
func LoadCosts(cacheDir, historyPath string) (CostFunc, error) {
	hist := runhistory.New()
	if historyPath != "" {
		var err error
		if hist, err = runhistory.Load(historyPath); err != nil {
			return nil, fmt.Errorf("shard history: %w", err)
		}
	}
	times, err := LoadTimes(cacheDir)
	if err != nil {
		return nil, err
	}
	walls := loadWalls(cacheDir)
	return func(pkg, name string) (int64, bool) {
		if name != "" {
			if ms, ok := hist.CostMS(pkg, name); ok {
				return ms, true
			}
			if s, ok := times[pkg+"."+name]; ok {
				return int64(s * 1000), true
			}
			return 0, false
		}
		var sum int64
		var found bool
		for key := range hist.Tests {
			if p, n, _ := strings.Cut(key, "#"); p == pkg {
				if ms, ok := hist.CostMS(p, n); ok {
					sum += ms
					found = true
				}
			}
		}
		if found {
			return sum, true
		}
		if w, ok := walls[pkg]; ok {
			return w, true
		}
		return 0, false
	}, nil
}

func unitKey(pkg, name string) string { return pkg + "#" + name }

// ShardPlan returns the part of plan that shard spec.Index of spec.Count runs, and the digest of every planned unit.
// A target with named tests is split test by test, a whole package stays in one piece; the shards are disjoint and their union is plan.
func ShardPlan(plan Plan, spec ShardSpec) (Plan, string) {
	var units []shard.Unit
	for _, t := range plan.Targets {
		for _, name := range unitNames(t) {
			cost, known := int64(0), false
			if spec.Cost != nil {
				cost, known = spec.Cost(t.Package, name)
			}
			units = append(units, shard.Unit{Key: unitKey(t.Package, name), Cost: cost, Known: known})
		}
	}
	assigned := shard.Assign(units, spec.Count)
	out := plan
	out.Targets = []Target{}
	for _, t := range plan.Targets {
		if len(t.Tests) == 0 {
			if assigned.Owner[unitKey(t.Package, "")] == spec.Index-1 {
				out.Targets = append(out.Targets, t)
			}
			continue
		}
		var mine []string
		for _, name := range t.Tests {
			if assigned.Owner[unitKey(t.Package, name)] == spec.Index-1 {
				mine = append(mine, name)
			}
		}
		if len(mine) > 0 {
			out.Targets = append(out.Targets, Target{Package: t.Package, Tests: mine})
		}
	}
	return out, assigned.Digest
}

// ShardPackages returns the paths of paths that shard spec.Index of spec.Count owns, and the digest of the set.
func ShardPackages(paths []string, spec ShardSpec) ([]string, string) {
	units := make([]shard.Unit, len(paths))
	for i, p := range paths {
		units[i] = shard.Unit{Key: p}
		if spec.Cost != nil {
			units[i].Cost, units[i].Known = spec.Cost(p, "")
		}
	}
	assigned := shard.Assign(units, spec.Count)
	var mine []string
	for _, p := range paths {
		if assigned.Owner[p] == spec.Index-1 {
			mine = append(mine, p)
		}
	}
	return mine, assigned.Digest
}

func unitNames(t Target) []string {
	if len(t.Tests) == 0 {
		return []string{""}
	}
	return t.Tests
}

// ShardInfo is the marker a shard report carries so a merge can prove the shards planned the same work.
func ShardInfo(spec ShardSpec, digest, mutateDigest string) *report.Shard {
	return &report.Shard{Index: spec.Index, Count: spec.Count, Digest: digest, MutateDigest: mutateDigest}
}
