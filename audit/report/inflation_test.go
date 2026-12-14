package report

import "testing"

func mutant(pkg, fn, file string, st Status) Mutant {
	return Mutant{Package: pkg, Function: fn, File: file, Status: st}
}

func TestInflationCountsFunctions(t *testing.T) {
	r := &Report{Mutation: &Mutation{Mutants: []Mutant{
		mutant("m/a", "Add", "a/a.go", Killed),
		mutant("m/a", "Add", "a/a.go", Survived),
		mutant("m/a", "Sub", "a/a.go", Survived),
		mutant("m/a", "Mul", "a/a.go", TimedOut),
		mutant("m/a", "Div", "a/a.go", NotCovered),
		mutant("m/a", "Neg", "a/a.go", CompileError),
		mutant("m/a", "Abs", "a/a.go", Skipped),
		mutant("m/b", "Add", "b/b.go", Survived),
	}}}
	r.Inflation()
	s := r.Summary
	if s.CoveredFunctions != 4 || s.ProvenFunctions != 2 || s.CoverageInflation != 0.5 {
		t.Errorf("covered=%d proven=%d inflation=%v, want 4, 2, 0.5", s.CoveredFunctions, s.ProvenFunctions, s.CoverageInflation)
	}
}

func TestInflationNoMutation(t *testing.T) {
	r := &Report{Findings: []Finding{{Rule: "VXA007", File: "a/a_test.go", Test: "TestA"}}}
	r.Inflation()
	s := r.Summary
	if s.CoveredFunctions != 0 || s.CoverageInflation != 0 || s.FillerTests != 1 {
		t.Errorf("summary = %+v", s)
	}
}

func TestInflationFillerDedupe(t *testing.T) {
	r := &Report{
		Findings: []Finding{
			{Rule: "VXA007", File: "a/a_test.go", Test: "TestWeak"},
			{Rule: "VXA008", File: "a/a_test.go", Test: "TestWeak"},
			{Rule: "VXA001", File: "a/b_test.go", Test: "TestNone"},
			{Rule: "VXA003", File: "a/a_test.go", Test: "TestSleepy"},
			{Rule: "VXA005", File: "a/a_test.go", Test: "TestEmpty"},
			{Rule: "VXA004", File: "a/a_test.go"},
		},
		Mutation: &Mutation{
			Matrix:  true,
			Mutants: []Mutant{mutant("m/a", "Add", "a/a.go", Killed)},
			Tests: []TestResult{
				{Package: "m/a", Name: "TestWeak", Covers: 3, Kills: 0},
				{Package: "m/a", Name: "TestCover", Covers: 2, Kills: 0},
				{Package: "m/a", Name: "TestGood", Covers: 2, Kills: 1},
				{Package: "m/a", Name: "TestIdle", Covers: 0, Kills: 0},
			},
		},
	}
	r.Inflation()
	if got := r.Summary.FillerTests; got != 4 {
		t.Errorf("filler tests = %d, want 4 (TestWeak, TestNone, TestEmpty, TestCover)", got)
	}
}

func TestInflationNeedsMatrix(t *testing.T) {
	r := &Report{Mutation: &Mutation{Tests: []TestResult{{Package: "m/a", Name: "TestCover", Covers: 2}}}}
	r.Inflation()
	if r.Summary.FillerTests != 0 {
		t.Errorf("filler tests = %d, want 0 without a matrix run", r.Summary.FillerTests)
	}
}

func TestInflationKeepsOtherFields(t *testing.T) {
	r := &Report{Summary: Summary{Findings: 7, Killed: 3, FillerTests: 9, CoverageInflation: 0.9}}
	r.Inflation()
	if r.Summary.Findings != 7 || r.Summary.Killed != 3 || r.Summary.FillerTests != 0 || r.Summary.CoverageInflation != 0 {
		t.Errorf("summary = %+v", r.Summary)
	}
}
