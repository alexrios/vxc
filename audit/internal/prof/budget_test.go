package prof

import (
	"path/filepath"
	"testing"
	"time"
)

func TestParseRate1CutsReadsOnlyTheMarkerLines(t *testing.T) {
	got := parseRate1Cuts("ok\n" + rate1CutMarker + "TestA\n--- PASS\n" + rate1CutMarker + "TestB\n" + rate1CutMarker + "\n")
	if len(got) != 2 || got[0] != "TestA" || got[1] != "TestB" {
		t.Fatalf("cuts = %v", got)
	}
}

func TestATestPastTheRate1BudgetIsReportedNotMeasured(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("testdata", "budgetfixture"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		budget  time.Duration
		skipped bool
	}{{"within budget", -1, false}, {"past budget", 300 * time.Millisecond, true}} {
		res, err := ProfileTests(t.Context(), Options{Root: root, Patterns: []string{"."}, Jobs: 1, AllocTestBudget: c.budget})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Tests) != 1 || !res.Tests[0].Passed {
			t.Fatalf("%s: tests = %+v", c.name, res.Tests)
		}
		tp := res.Tests[0]
		if got := tp.AllocExactSkipped != ""; got != c.skipped {
			t.Errorf("%s: unmeasured = %q, want skipped %v", c.name, tp.AllocExactSkipped, c.skipped)
		}
		if c.skipped && (tp.AllocBytes != 0 || tp.AllocObjects != 0) {
			t.Errorf("%s: a test not measured must carry no allocation, got %d B", c.name, tp.AllocBytes)
		}
		if !c.skipped && tp.AllocObjects < 1000 {
			t.Errorf("%s: objects = %d, want the burn measured", c.name, tp.AllocObjects)
		}
	}
}
