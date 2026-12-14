package insights

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func budgetFixture() ([]report.Mutant, []report.TestResult) {
	mutants := []report.Mutant{
		{Package: "ex/p", KilledBy: []string{"TestA", "TestB"}},
		{Package: "ex/p", KilledBy: []string{"TestA"}},
		{Package: "ex/p", KilledBy: []string{"TestC"}},
		{Package: "ex/p", KilledBy: []string{"TestB"}},
		{Package: "ex/p"},
	}
	tests := []report.TestResult{
		{Package: "ex/p", Name: "TestA", WallMS: 100},
		{Package: "ex/p", Name: "TestB", WallMS: 50},
		{Package: "ex/p", Name: "TestC", WallMS: 10},
	}
	return mutants, tests
}

func TestPlanBudgetUnlimitedOrderAndCurve(t *testing.T) {
	mutants, tests := budgetFixture()
	b := PlanBudget(mutants, tests, -1)
	wantOrder := []string{"TestC", "TestB", "TestA"}
	var got []string
	for _, p := range b.Selected {
		got = append(got, p.Name)
	}
	if !reflect.DeepEqual(got, wantOrder) {
		t.Fatalf("order = %v, want %v", got, wantOrder)
	}
	if b.Universe != 4 || b.Killed != 4 || b.Percent != 100 {
		t.Fatalf("universe/killed/percent = %d/%d/%v, want 4/4/100", b.Universe, b.Killed, b.Percent)
	}
	wantCurve := []CurvePoint{
		{Tests: 0, WallMS: 0, Killed: 0, Percent: 0},
		{Tests: 1, WallMS: 10, Killed: 1, Percent: 25},
		{Tests: 2, WallMS: 60, Killed: 3, Percent: 75},
		{Tests: 3, WallMS: 160, Killed: 4, Percent: 100},
	}
	if !reflect.DeepEqual(b.Curve, wantCurve) {
		t.Fatalf("curve = %+v, want %+v", b.Curve, wantCurve)
	}
}

func TestPlanBudgetFitsBudget(t *testing.T) {
	mutants, tests := budgetFixture()
	b := PlanBudget(mutants, tests, 60)
	if b.SelectedMS > 60 {
		t.Fatalf("selected %d ms over budget 60", b.SelectedMS)
	}
	if len(b.Selected) != 2 || b.Selected[0].Name != "TestC" || b.Selected[1].Name != "TestB" {
		t.Fatalf("selected = %+v, want TestC then TestB", b.Selected)
	}
	if math.Abs(b.Percent-75) > 1e-9 || b.Killed != 3 {
		t.Fatalf("percent/killed = %v/%d, want 75/3", b.Percent, b.Killed)
	}
}

func TestPlanBudgetZeroBudgetSelectsNothing(t *testing.T) {
	mutants, tests := budgetFixture()
	if b := PlanBudget(mutants, tests, 0); len(b.Selected) != 0 || b.Percent != 0 {
		t.Fatalf("zero budget = %+v", b)
	}
}

func TestPlanBudgetCrossPackageKillerResolves(t *testing.T) {
	mutants := []report.Mutant{{Package: "ex/p", KilledBy: []string{"ex/other.TestZ"}}}
	tests := []report.TestResult{{Package: "ex/other", Name: "TestZ", WallMS: 3}}
	b := PlanBudget(mutants, tests, -1)
	if len(b.Selected) != 1 || b.Selected[0].Package != "ex/other" || b.Percent != 100 {
		t.Fatalf("cross package = %+v", b)
	}
}

func TestPlanBudgetIsDeterministicOnTies(t *testing.T) {
	mutants := []report.Mutant{{Package: "ex/p", KilledBy: []string{"TestB"}}, {Package: "ex/p", KilledBy: []string{"TestA"}}}
	tests := []report.TestResult{{Package: "ex/p", Name: "TestB", WallMS: 5}, {Package: "ex/p", Name: "TestA", WallMS: 5}}
	first := PlanBudget(mutants, tests, -1)
	for i := 0; i < 20; i++ {
		if again := PlanBudget(mutants, tests, -1); !reflect.DeepEqual(first, again) {
			t.Fatalf("run %d differs", i)
		}
	}
	if first.Selected[0].Name != "TestA" {
		t.Fatalf("tie must break by name: %+v", first.Selected)
	}
}

func TestSuiteWallMS(t *testing.T) {
	_, tests := budgetFixture()
	if got := SuiteWallMS(tests); got != 160 {
		t.Fatalf("SuiteWallMS = %d, want 160", got)
	}
}

func TestWriteBudgetGoTestGroupsByPackage(t *testing.T) {
	b := Budget{Selected: []Pick{
		{Package: "ex/p", Name: "TestA"},
		{Package: "ex/q", Name: "TestQ"},
		{Package: "ex/p", Name: "TestB.x"},
	}}
	var buf bytes.Buffer
	if err := WriteBudget(&buf, "go-test", b); err != nil {
		t.Fatal(err)
	}
	want := "go test -count=1 -run '^(TestA|TestB\\.x)$' ex/p\ngo test -count=1 -run '^(TestQ)$' ex/q\n"
	if buf.String() != want {
		t.Fatalf("go-test output:\n%s\nwant:\n%s", buf.String(), want)
	}
}

func TestWriteBudgetListShowsCurve(t *testing.T) {
	mutants, tests := budgetFixture()
	var buf bytes.Buffer
	if err := WriteBudget(&buf, "list", PlanBudget(mutants, tests, 60)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "wall_ms\ttests\tkilled%") || !strings.Contains(buf.String(), "60\t2\t75.0") {
		t.Fatalf("list output lacks curve:\n%s", buf.String())
	}
}
