package report

import "testing"

func TestSummarizeFillsCoverageInflation(t *testing.T) {
	r := &Report{Mutation: &Mutation{Mutants: []Mutant{
		{Package: "p", Function: "A", Status: Killed},
		{Package: "p", Function: "B", Status: Survived},
		{Package: "p", Function: "C", Status: NotCovered},
	}}}
	r.Summarize()
	r.Summarize()
	s := r.Summary
	if s.CoveredFunctions != 2 || s.ProvenFunctions != 1 || s.CoverageInflation != 0.5 {
		t.Fatalf("covered=%d proven=%d inflation=%v, want 2 1 0.5", s.CoveredFunctions, s.ProvenFunctions, s.CoverageInflation)
	}
}
