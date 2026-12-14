package runhistory

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/insights"
)

func run(pass, fail int, ms int64) insights.Counts {
	return insights.Counts{Pass: pass, Fail: fail, ElapsedMS: ms}
}

func TestSameHashPassAndFailQuarantines(t *testing.T) {
	s := New()
	k := insights.Key{Package: "p", Name: "TestA"}
	s.Observe(map[string]string{"p": "h1"}, map[insights.Key]insights.Counts{k: run(1, 0, 10)})
	if s.Flaky("p", "TestA") {
		t.Fatal("one pass is not flaky")
	}
	s.Observe(map[string]string{"p": "h1"}, map[insights.Key]insights.Counts{k: run(0, 1, 12)})
	if !s.Flaky("p", "TestA") {
		t.Fatal("pass then fail on one hash must be flaky")
	}
}

func TestFailOnNewHashIsARealFailure(t *testing.T) {
	s := New()
	k := insights.Key{Package: "p", Name: "TestA"}
	s.Observe(map[string]string{"p": "h1"}, map[insights.Key]insights.Counts{k: run(1, 0, 10)})
	s.Observe(map[string]string{"p": "h2"}, map[insights.Key]insights.Counts{k: run(0, 1, 10)})
	if s.Flaky("p", "TestA") {
		t.Fatal("pass on one hash and fail on another is a regression, not flakiness")
	}
	gating, quarantined := s.Gate([]insights.Key{k})
	if len(gating) != 1 || len(quarantined) != 0 {
		t.Fatalf("gate = %v %v", gating, quarantined)
	}
}

func TestGateSplitsQuarantinedFailures(t *testing.T) {
	s := New()
	flaky := insights.Key{Package: "p", Name: "TestFlaky"}
	solid := insights.Key{Package: "p", Name: "TestSolid"}
	s.Observe(map[string]string{"p": "h"}, map[insights.Key]insights.Counts{flaky: run(1, 1, 5), solid: run(1, 0, 5)})
	gating, quarantined := s.Gate([]insights.Key{flaky, solid})
	if len(gating) != 1 || gating[0] != solid || len(quarantined) != 1 || quarantined[0] != flaky {
		t.Fatalf("gate = %v %v", gating, quarantined)
	}
	if !strings.Contains(Report(quarantined), "QUARANTINED") || Report(nil) != "" {
		t.Fatal("report text wrong")
	}
}

func TestCostIsMedianOfLastSamples(t *testing.T) {
	s := New()
	k := insights.Key{Package: "p", Name: "TestA"}
	for _, ms := range []int64{100, 10, 20, 30, 40, 50} {
		s.Observe(nil, map[insights.Key]insights.Counts{k: run(1, 0, ms)})
	}
	got, ok := s.CostMS("p", "TestA")
	if !ok || got != 30 {
		t.Fatalf("cost = %d %v, want 30", got, ok)
	}
	if _, ok := s.CostMS("p", "Missing"); ok {
		t.Fatal("unknown test has no cost")
	}
}

func TestHashesAreBounded(t *testing.T) {
	s := New()
	k := insights.Key{Package: "p", Name: "TestA"}
	for i := range 20 {
		s.Observe(map[string]string{"p": string(rune('a' + i))}, map[insights.Key]insights.Counts{k: run(1, 0, 1)})
	}
	if n := len(s.Tests["p#TestA"].Seen); n != maxHashes {
		t.Fatalf("kept %d hashes, want %d", n, maxHashes)
	}
}

func TestSaveLoadRoundTripAndRetain(t *testing.T) {
	s := New()
	a := insights.Key{Package: "p", Name: "TestA"}
	b := insights.Key{Package: "p", Name: "TestB"}
	s.Observe(map[string]string{"p": "h"}, map[insights.Key]insights.Counts{a: run(1, 1, 7), b: run(1, 0, 9)})
	s.Retain(func(_, name string) bool { return name == "TestA" })
	path := filepath.Join(t.TempDir(), "h.json")
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tests) != 1 || !got.Flaky("p", "TestA") {
		t.Fatalf("round trip lost data: %+v", got)
	}
	missing, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || len(missing.Tests) != 0 {
		t.Fatalf("missing file = %+v %v", missing, err)
	}
}

func TestJudgeQuarantinesFlakyAndGatesBuildBreaks(t *testing.T) {
	s := New()
	flaky := insights.Key{Package: "p", Name: "TestFlaky"}
	s.Observe(map[string]string{"p": "h"}, map[insights.Key]insights.Counts{flaky: run(1, 1, 5)})
	stream := []byte(`{"Action":"fail","Package":"p","Test":"TestFlaky"}
{"Action":"fail","Package":"p"}
{"Action":"fail","Package":"q"}
`)
	v, err := s.Judge(stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Quarantined) != 1 || len(v.Gating) != 0 || len(v.Broken) != 1 || v.Broken[0] != "q" || v.Pass() {
		t.Fatalf("verdict = %+v", v)
	}
	ok, err := s.Judge([]byte(`{"Action":"fail","Package":"p","Test":"TestFlaky"}` + "\n" + `{"Action":"fail","Package":"p"}` + "\n"))
	if err != nil || !ok.Pass() || len(ok.Quarantined) != 1 {
		t.Fatalf("only a quarantined failure must pass: %+v %v", ok, err)
	}
}

func TestAddFeedsTheStoreFromAnySource(t *testing.T) {
	s := New()
	s.Add("p", "TestA", "h", 1, 0, 10)
	s.Add("p", "TestA", "h", 0, 1, 12)
	if !s.Flaky("p", "TestA") {
		t.Fatal("Add must record outcomes per hash")
	}
}

func TestCalibrationIsTheMedianRatioOfTheLastRuns(t *testing.T) {
	s := New()
	if s.Calibration() != 1 {
		t.Fatal("no history means ratio 1")
	}
	for _, actual := range []int64{300, 900, 600, 0} {
		s.ObserveWall(100, actual)
	}
	if got := s.Calibration(); got != 6 {
		t.Fatalf("Calibration = %v, want 6", got)
	}
	s.ObserveWall(100, 100000)
	s.ObserveWall(100, 100000)
	if got := s.Calibration(); got != 8 {
		t.Fatalf("Calibration = %v, want the cap 8", got)
	}
}

func TestSavingCalibrationLearnsFromRealSavings(t *testing.T) {
	s := New()
	if s.SavingCalibration() != 1 {
		t.Fatal("no history means ratio 1")
	}
	for _, actual := range []int64{-200, -100, 50} {
		s.ObserveSaving(100, actual)
	}
	if got := s.SavingCalibration(); got != 0 {
		t.Fatalf("SavingCalibration = %v, want 0 after losses", got)
	}
	for _, actual := range []int64{300, 400} {
		s.ObserveSaving(100, actual)
	}
	if got := s.SavingCalibration(); got != 0.5 {
		t.Fatalf("SavingCalibration = %v, want 0.5", got)
	}
}
