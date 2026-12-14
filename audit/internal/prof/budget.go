package prof

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const (
	baselineVersion = 1
)

// Tolerance is the effect a test must show before it counts as a change: a relative growth and an absolute floor, both required.
type Tolerance struct {
	Wall            float64 `json:"tol_wall"`
	Alloc           float64 `json:"tol_alloc"`
	WallFloorMS     float64 `json:"floor_wall_ms"`
	AllocFloorBytes float64 `json:"floor_alloc_bytes"`
}

// DefaultTolerance is 5 percent and at least 1 ms of wall, 5 percent and at least 64 KiB of allocation.
var DefaultTolerance = Tolerance{Wall: 0.05, Alloc: 0.05, WallFloorMS: 1, AllocFloorBytes: 64 << 10}

// BaselineTest is the recorded cost of one test.
type BaselineTest struct {
	WallMS     []float64 `json:"wall_ms"`
	AllocBytes int64     `json:"alloc_bytes"`
}

// Baseline is the budget file: the best known cost of every test.
type Baseline struct {
	Version int                     `json:"version"`
	Tests   map[string]BaselineTest `json:"tests"`

	Benchmarks map[string]BaselineBench `json:"benchmarks,omitempty"`
}

// Verdict compares one metric of one test with its baseline.
type Verdict struct {
	Test        string  `json:"test"`
	Metric      string  `json:"metric"`
	Base        float64 `json:"base"`
	Now         float64 `json:"now"`
	DeltaPct    float64 `json:"delta_pct"`
	P           float64 `json:"p"`
	CILoPct     float64 `json:"ci_lo_pct,omitempty"`
	CIHiPct     float64 `json:"ci_hi_pct,omitempty"`
	Regression  bool    `json:"regression"`
	Improvement bool    `json:"improvement"`
}

// NewBaseline records the current cost of every test.
func NewBaseline(res *Result) *Baseline {
	b := &Baseline{Version: baselineVersion, Tests: map[string]BaselineTest{}}
	for _, t := range res.Tests {
		b.Tests[t.ID()] = BaselineTest{WallMS: slices.Clone(t.WallMS), AllocBytes: t.AllocBytes}
	}
	return b
}

// KeepBenchmarks copies the benchmark section of old into next, so a tests run never erases it.
func KeepBenchmarks(next, old *Baseline) *Baseline {
	if old != nil {
		next.Benchmarks = maps.Clone(old.Benchmarks)
	}
	return next
}

// LoadBaseline reads a budget file; a missing file returns os.ErrNotExist.
func LoadBaseline(path string) (*Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("budget %s: %w", path, err)
	}
	if b.Version != baselineVersion {
		return nil, fmt.Errorf("budget %s: version %d, want %d", path, b.Version, baselineVersion)
	}
	if b.Tests == nil {
		b.Tests = map[string]BaselineTest{}
	}
	return &b, nil
}

// Save writes the budget file.
func (b *Baseline) Save(path string) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("budget: %w", err)
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Check compares every test with the baseline. A wall regression needs both a relative growth past the tolerance and Mann-Whitney p below 0.05.
func Check(base *Baseline, res *Result, tol Tolerance) []Verdict {
	var out []Verdict
	for _, t := range res.Tests {
		bt, ok := base.Tests[t.ID()]
		if !ok {
			continue
		}
		if !t.Passed {
			out = append(out, Verdict{Test: t.ID(), Metric: "pass", Regression: true})
			continue
		}
		out = append(out, wallVerdict(t, bt, tol), allocVerdict(t, bt, tol))
	}
	return out
}

func wallVerdict(t *TestProfile, bt BaselineTest, tol Tolerance) Verdict {
	v := Verdict{Test: t.ID(), Metric: "wall_ms", Base: stats.Median(bt.WallMS), Now: stats.Median(t.WallMS), P: 1}
	if len(bt.WallMS) > 1 && len(t.WallMS) > 1 {
		v.P = stats.MannWhitneyP(bt.WallMS, t.WallMS)
	}
	v.DeltaPct = pct(v.Base, v.Now)
	v.Regression = v.P < significance && v.Now > v.Base*(1+tol.Wall) && v.Now-v.Base >= tol.WallFloorMS
	v.Improvement = v.P < significance && v.Now < v.Base*(1-tol.Wall) && v.Base-v.Now >= tol.WallFloorMS
	return v
}

func allocVerdict(t *TestProfile, bt BaselineTest, tol Tolerance) Verdict {
	v := Verdict{Test: t.ID(), Metric: "alloc_bytes", Base: float64(bt.AllocBytes), Now: float64(t.AllocBytes), P: 1}
	v.DeltaPct = pct(v.Base, v.Now)
	v.Regression = v.Now > v.Base*(1+tol.Alloc) && v.Now-v.Base >= tol.AllocFloorBytes
	v.Improvement = v.Now < v.Base*(1-tol.Alloc) && v.Base-v.Now >= tol.AllocFloorBytes
	return v
}

func pct(base, now float64) float64 {
	if base == 0 {
		return 0
	}
	return 100 * (now - base) / base
}

// Regressed reports whether any verdict is a regression.
func Regressed(vs []Verdict) bool {
	return slices.ContainsFunc(vs, func(v Verdict) bool { return v.Regression })
}

// Ratchet returns the baseline tightened by res: new tests are added, significantly better metrics replace the old ones, nothing ever gets worse.
func Ratchet(base *Baseline, res *Result, vs []Verdict) *Baseline {
	out := &Baseline{Version: baselineVersion, Tests: maps.Clone(base.Tests), Benchmarks: maps.Clone(base.Benchmarks)}
	better := map[string]map[string]bool{}
	for _, v := range vs {
		if v.Improvement {
			if better[v.Test] == nil {
				better[v.Test] = map[string]bool{}
			}
			better[v.Test][v.Metric] = true
		}
	}
	for _, t := range res.Tests {
		old, ok := base.Tests[t.ID()]
		if !ok && t.Passed {
			out.Tests[t.ID()] = BaselineTest{WallMS: slices.Clone(t.WallMS), AllocBytes: t.AllocBytes}
			continue
		}
		if b := better[t.ID()]; b["wall_ms"] {
			old.WallMS = slices.Clone(t.WallMS)
		} else if b == nil {
			continue
		}
		if better[t.ID()]["alloc_bytes"] {
			old.AllocBytes = t.AllocBytes
		}
		out.Tests[t.ID()] = old
	}
	return out
}
