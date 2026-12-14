package insights

import (
	"math"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

type fixtureTest struct {
	name    string
	wall    int64
	outcome string
}

func fixtureRuns(perRun ...[]fixtureTest) []Run {
	runs := make([]Run, len(perRun))
	for i, tests := range perRun {
		runs[i].WallMS = 1000
		for _, t := range tests {
			runs[i].Tests = append(runs[i].Tests, TestRecord{Package: "ex/p", Name: t.name, WallMS: t.wall, Outcome: t.outcome})
		}
	}
	return runs
}

func repeat(n int, t []fixtureTest) [][]fixtureTest {
	out := make([][]fixtureTest, n)
	for i := range out {
		out[i] = t
	}
	return out
}

func TestAnalyzeSlowestRanksByRecentMedian(t *testing.T) {
	runs := fixtureRuns(repeat(12, []fixtureTest{{"TestFast", 10, Pass}, {"TestSlow", 500, Pass}})...)
	h := Analyze(runs, nil)
	if len(h.Slowest) != 2 || h.Slowest[0].Name != "TestSlow" || h.Slowest[1].Name != "TestFast" {
		t.Fatalf("Slowest = %+v, want TestSlow then TestFast", h.Slowest)
	}
	if h.Slowest[0].RecentMS != 500 || h.Slowest[0].TrendPct != 0 {
		t.Fatalf("TestSlow recent/trend = %v/%v, want 500/0", h.Slowest[0].RecentMS, h.Slowest[0].TrendPct)
	}
}

func TestAnalyzeTrendComparesLastTenWithTenBefore(t *testing.T) {
	var perRun [][]fixtureTest
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestX", 100, Pass}})
	}
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestX", 150, Pass}})
	}
	h := Analyze(fixtureRuns(perRun...), nil)
	if got := h.Slowest[0].TrendPct; math.Abs(got-50) > 1e-9 {
		t.Fatalf("TrendPct = %v, want 50", got)
	}
}

func TestAnalyzeDetectsSignificantTwofoldRegression(t *testing.T) {
	var perRun [][]fixtureTest
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestSlow", 100 + int64(i), Pass}, {"TestSteady", 100 + int64(i), Pass}})
	}
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestSlow", 400 + int64(i), Pass}, {"TestSteady", 101 + int64(i), Pass}})
	}
	h := Analyze(fixtureRuns(perRun...), nil)
	if len(h.Regressed) != 1 || h.Regressed[0].Name != "TestSlow" {
		t.Fatalf("Regressed = %+v, want only TestSlow", h.Regressed)
	}
	if h.Regressed[0].P >= alpha {
		t.Fatalf("regression p = %v, want < %v", h.Regressed[0].P, alpha)
	}
}

func TestAnalyzeNoRegressionBelowTwofold(t *testing.T) {
	var perRun [][]fixtureTest
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestX", 100, Pass}})
	}
	for i := 0; i < 10; i++ {
		perRun = append(perRun, []fixtureTest{{"TestX", 150, Pass}})
	}
	if h := Analyze(fixtureRuns(perRun...), nil); len(h.Regressed) != 0 {
		t.Fatalf("1.5x slowdown must not be a regression: %+v", h.Regressed)
	}
}

func TestAnalyzeFlakyCountsFailThenPassAndMixedRuns(t *testing.T) {
	runs := fixtureRuns(
		[]fixtureTest{{"TestFlip", 1, Pass}},
		[]fixtureTest{{"TestFlip", 1, Fail}},
		[]fixtureTest{{"TestFlip", 1, Pass}},
		[]fixtureTest{{"TestFlip", 1, Pass}},
		[]fixtureTest{{"TestMixed", 1, Flaky}},
		[]fixtureTest{{"TestSolid", 1, Pass}},
		[]fixtureTest{{"TestSolid", 1, Fail}},
	)
	h := Analyze(runs, nil)
	got := map[string]FlakyScore{}
	for _, f := range h.Flaky {
		got[f.Name] = f
	}
	if _, ok := got["TestSolid"]; ok {
		t.Fatalf("pass then fail is not flaky: %+v", got["TestSolid"])
	}
	if f := got["TestFlip"]; f.Events != 1 || f.Runs != 4 || f.Score != WilsonLower(1, 4) {
		t.Fatalf("TestFlip = %+v, want 1 event in 4 runs", f)
	}
	if f := got["TestMixed"]; f.Events != 1 {
		t.Fatalf("TestMixed = %+v, want 1 event", f)
	}
	if h.Flaky[0].Score < h.Flaky[len(h.Flaky)-1].Score {
		t.Fatalf("flaky not sorted by score: %+v", h.Flaky)
	}
}

func TestAnalyzeUnusedNeedsNeverFailingAndZeroUniqueKills(t *testing.T) {
	runs := fixtureRuns(
		[]fixtureTest{{"TestUnused", 5, Pass}, {"TestUsed", 5, Pass}, {"TestOnceFailed", 5, Pass}},
		[]fixtureTest{{"TestUnused", 5, Pass}, {"TestUsed", 5, Pass}, {"TestOnceFailed", 5, Fail}},
	)
	latest := &report.Report{Mutation: &report.Mutation{Tests: []report.TestResult{
		{Package: "ex/p", Name: "TestUnused", WallMS: 5, UniqueKills: 0},
		{Package: "ex/p", Name: "TestUsed", WallMS: 5, UniqueKills: 2},
		{Package: "ex/p", Name: "TestOnceFailed", WallMS: 5, UniqueKills: 0},
	}}}
	h := Analyze(runs, latest)
	if len(h.Unused) != 1 || h.Unused[0] != (Ref{Package: "ex/p", Name: "TestUnused", WallMS: 5}) {
		t.Fatalf("Unused = %+v, want only TestUnused", h.Unused)
	}
}

func TestAnalyzeUnusedNeedsLatestReport(t *testing.T) {
	runs := fixtureRuns([]fixtureTest{{"TestX", 5, Pass}})
	if h := Analyze(runs, nil); h.Unused != nil {
		t.Fatalf("without a latest report nothing is proven unused: %+v", h.Unused)
	}
}

func TestAnalyzeSuiteTrend(t *testing.T) {
	var runs []Run
	for i := 0; i < 20; i++ {
		wall := int64(1000)
		if i >= 10 {
			wall = 2000
		}
		runs = append(runs, Run{WallMS: wall})
	}
	h := Analyze(runs, nil)
	if h.Suite.Runs != 20 || h.Suite.RecentMS != 2000 || h.Suite.PreviousMS != 1000 || h.Suite.TrendPct != 100 {
		t.Fatalf("Suite = %+v, want 2000 vs 1000 (+100%%)", h.Suite)
	}
}

func TestAnalyzeEmptyHistory(t *testing.T) {
	h := Analyze(nil, nil)
	if h.Runs != 0 || len(h.Slowest) != 0 || len(h.Flaky) != 0 {
		t.Fatalf("empty history = %+v", h)
	}
}
