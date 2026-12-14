package insights

import (
	"cmp"
	"slices"

	"github.com/versatile-sh/vxc/audit/internal/stats"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	window        = 10
	topSlow       = 10
	minSamples    = 5
	regressRatio  = 2.0
	alpha         = 0.05
	suiteAlertPct = 25.0
)

// Health is the test-health read of a history: the suite trend and, per test, its slowness, regressions, unused and flaky signals.
type Health struct {
	Runs      int          `json:"runs"`
	Suite     SuiteTrend   `json:"suite"`
	Slowest   []TestTrend  `json:"slowest"`
	Regressed []Regression `json:"regressed"`
	Unused    []Ref        `json:"unused"`
	Flaky     []FlakyScore `json:"flaky"`
}

// SuiteTrend is the median wall of whole runs over the last 10 runs against the 10 before them.
type SuiteTrend struct {
	Runs       int     `json:"runs"`
	RecentMS   float64 `json:"recent_ms"`
	PreviousMS float64 `json:"previous_ms"`
	TrendPct   float64 `json:"trend_pct"`
}

// TestTrend is the median wall of one test over its last 10 runs against the 10 before them.
type TestTrend struct {
	Package    string  `json:"package"`
	Name       string  `json:"name"`
	Runs       int     `json:"runs"`
	RecentMS   float64 `json:"recent_ms"`
	PreviousMS float64 `json:"previous_ms"`
	TrendPct   float64 `json:"trend_pct"`
}

// Regression is a test whose recent median wall is over twice its previous one, with a one-sided Mann-Whitney p-value under 0.05.
type Regression struct {
	TestTrend
	P float64 `json:"p"`
}

// Ref names a test with its wall in the latest report.
type Ref struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	WallMS  int64  `json:"wall_ms"`
}

// FlakyScore counts the runs of one test that were flaky or went fail then pass; Score is the 95 percent Wilson lower bound of that rate.
type FlakyScore struct {
	Package string  `json:"package"`
	Name    string  `json:"name"`
	Runs    int     `json:"runs"`
	Events  int     `json:"events"`
	Score   float64 `json:"score"`
}

// Analyze reads the history runs; latest, when not nil, proves which never-failing tests kill no unique mutant.
func Analyze(runs []Run, latest *report.Report) Health {
	h := Health{Runs: len(runs), Suite: suiteTrend(runs)}
	samples := samplesByTest(runs)
	keys := sortedSampleKeys(samples)
	for _, k := range keys {
		s := samples[k]
		recent, previous := windows(walls(s))
		tr := newTestTrend(k, len(s), recent, previous)
		h.Slowest = append(h.Slowest, tr)
		if isRegression(recent, previous) {
			h.Regressed = append(h.Regressed, Regression{TestTrend: tr, P: stats.MannWhitneyGreater(recent, previous)})
		}
		if events := flakyEvents(s); events > 0 {
			h.Flaky = append(h.Flaky, FlakyScore{Package: k.Package, Name: k.Name, Runs: len(s), Events: events, Score: WilsonLower(events, len(s))})
		}
	}
	slices.SortFunc(h.Slowest, func(a, b TestTrend) int {
		return cmp.Or(cmp.Compare(b.RecentMS, a.RecentMS), compareKeys(Key{a.Package, a.Name}, Key{b.Package, b.Name}))
	})
	h.Slowest = h.Slowest[:min(topSlow, len(h.Slowest))]
	slices.SortFunc(h.Flaky, func(a, b FlakyScore) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), compareKeys(Key{a.Package, a.Name}, Key{b.Package, b.Name}))
	})
	h.Unused = unusedTests(samples, latest)
	return h
}

func newTestTrend(k Key, runs int, recent, previous []float64) TestTrend {
	recentMS, previousMS := stats.Median(recent), stats.Median(previous)
	return TestTrend{Package: k.Package, Name: k.Name, Runs: runs, RecentMS: recentMS, PreviousMS: previousMS, TrendPct: pct(recentMS, previousMS)}
}

func isRegression(recent, previous []float64) bool {
	if len(recent) < minSamples || len(previous) < minSamples {
		return false
	}
	prev := stats.Median(previous)
	return prev > 0 && stats.Median(recent) > regressRatio*prev && stats.MannWhitneyGreater(recent, previous) < alpha
}

func suiteTrend(runs []Run) SuiteTrend {
	walls := make([]float64, len(runs))
	for i, r := range runs {
		walls[i] = float64(r.WallMS)
	}
	recent, previous := windows(walls)
	recentMS, previousMS := stats.Median(recent), stats.Median(previous)
	return SuiteTrend{Runs: len(runs), RecentMS: recentMS, PreviousMS: previousMS, TrendPct: pct(recentMS, previousMS)}
}

func unusedTests(samples map[Key][]sample, latest *report.Report) []Ref {
	if latest == nil || latest.Mutation == nil {
		return nil
	}
	var out []Ref
	for _, t := range latest.Mutation.Tests {
		k := Key{t.Package, t.Name}
		s, ran := samples[k]
		if !ran || t.UniqueKills > 0 || !allOutcomes(s, Pass) {
			continue
		}
		out = append(out, Ref{Package: k.Package, Name: k.Name, WallMS: t.WallMS})
	}
	slices.SortFunc(out, func(a, b Ref) int { return compareKeys(Key{a.Package, a.Name}, Key{b.Package, b.Name}) })
	return out
}

func allOutcomes(s []sample, outcome string) bool {
	for _, x := range s {
		if x.outcome != outcome {
			return false
		}
	}
	return true
}

func flakyEvents(s []sample) int {
	events := 0
	for i, x := range s {
		if x.outcome == Flaky || (i > 0 && s[i-1].outcome == Fail && x.outcome == Pass) {
			events++
		}
	}
	return events
}

func pct(recent, previous float64) float64 {
	if previous == 0 {
		return 0
	}
	return (recent - previous) / previous * 100
}

func windows[T any](xs []T) (recent, previous []T) {
	n := len(xs)
	return xs[max(0, n-window):], xs[max(0, n-2*window):max(0, n-window)]
}

type sample struct {
	wall    float64
	outcome string
}

func samplesByTest(runs []Run) map[Key][]sample {
	out := map[Key][]sample{}
	for _, r := range runs {
		for _, t := range r.Tests {
			k := Key{t.Package, t.Name}
			out[k] = append(out[k], sample{float64(t.WallMS), t.Outcome})
		}
	}
	return out
}

func walls(s []sample) []float64 {
	out := make([]float64, len(s))
	for i, x := range s {
		out[i] = x.wall
	}
	return out
}

func sortedSampleKeys(m map[Key][]sample) []Key {
	keys := make([]Key, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, compareKeys)
	return keys
}

func compareKeys(a, b Key) int {
	return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name))
}
