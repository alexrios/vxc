package ci

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestAddedTestsListsOnlyNewTopLevelTests(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n\nfunc TestAddZero(t *testing.T) {}\n\nfunc helper() {}\n"})
	opts := options(t, dir)
	lst, err := load(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	added, err := AddedTests(t.Context(), opts, lst.tested)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || !added["example.com/fx/a.TestAddZero"] {
		t.Fatalf("added = %v, want only example.com/fx/a.TestAddZero", added)
	}
}

func TestNewTestFindingsFlagsOnlyCoveringTestsThatKillNothing(t *testing.T) {
	m := &report.Mutation{Tests: []report.TestResult{
		{Package: "p", Name: "TestNewWeak", Covers: 3, Kills: 0},
		{Package: "p", Name: "TestNewStrong", Covers: 3, Kills: 2},
		{Package: "p", Name: "TestNewFar", Covers: 0, Kills: 0},
		{Package: "p", Name: "TestOld", Covers: 3, Kills: 0},
	}}
	added := map[string]bool{"p.TestNewWeak": true, "p.TestNewStrong": true, "p.TestNewFar": true}
	got := NewTestFindings(added, m, nil)
	if len(got) != 1 || got[0].Test != "TestNewWeak" || got[0].Rule != ruleNewTestKillsNothing {
		t.Fatalf("findings = %+v, want only TestNewWeak", got)
	}
}

func TestBudgetFindingsNeedFactorAndAbsoluteSlowdown(t *testing.T) {
	res := &Result{Run: RunStats{Packages: []PackageResult{{Package: "p", Tests: []TestResult{
		{Name: "TestSlow", Status: StatusPass, Seconds: 1.0},
		{Name: "TestTiny", Status: StatusPass, Seconds: 0.03},
		{Name: "TestSame", Status: StatusPass, Seconds: 0.5},
		{Name: "TestNew", Status: StatusPass, Seconds: 9},
	}}}}}
	base := Times{"p.TestSlow": 0.3, "p.TestTiny": 0.01, "p.TestSame": 0.4}
	got := BudgetFindings(res, base, 2, 0.2, nil)
	if len(got) != 1 || got[0].Test != "TestSlow" {
		t.Fatalf("findings = %+v, want only TestSlow", got)
	}
	if len(BudgetFindings(res, nil, 2, 0.2, nil)) != 0 {
		t.Fatal("no baseline must raise no budget finding")
	}
}

func TestTimesRoundTripKeepsEarlierBaseline(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	first := &Result{Run: RunStats{Packages: []PackageResult{{Package: "p", Tests: []TestResult{{Name: "TestA", Status: StatusPass, Seconds: 0.5}}}}}}
	if err := SaveTimes(dir, Times{"p.TestOld": 1}, first); err != nil {
		t.Fatal(err)
	}
	got, err := LoadTimes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got["p.TestA"] != 0.5 || got["p.TestOld"] != 1 {
		t.Fatalf("times = %v, want TestA 0.5 and TestOld kept", got)
	}
	if empty, err := LoadTimes(filepath.Join(dir, "missing")); err != nil || len(empty) != 0 {
		t.Fatalf("missing baseline = %v, %v, want empty", empty, err)
	}
}
