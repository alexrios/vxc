package report

import "testing"

func TestTimedOutMutantCountsAsDetectedInTheScore(t *testing.T) {
	r := &Report{Mutation: &Mutation{Mutants: []Mutant{
		{Status: Killed}, {Status: TimedOut}, {Status: TimedOut}, {Status: Survived},
	}}}
	r.Summarize()
	if r.Summary.TimedOut != 2 || r.Summary.MutationScore != 0.75 {
		t.Fatalf("summary = %+v, want 2 timed out and score 0.75", r.Summary)
	}
}
