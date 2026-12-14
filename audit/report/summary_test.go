package report

import "testing"

func TestSummarizeCountsFindingsMutantsAndPasses(t *testing.T) {
	r := &Report{
		Findings: []Finding{{Rule: "VX001"}, {Rule: "VX002"}},
		Passes:   []Pass{{Name: "list", WallMS: 40}, {Name: "smell", WallMS: 10}},
		Mutation: &Mutation{
			Mutants: []Mutant{
				{ID: 1, Status: Killed},
				{ID: 2, Status: Survived},
				{ID: 3, Status: NotCovered},
			},
			Candidates: []DeletionCandidate{{Test: "TestA", WallMS: 100}, {Test: "TestB", WallMS: 50}},
		},
	}
	r.Summarize()
	want := Summary{
		Findings:         2,
		Mutants:          3,
		Killed:           1,
		Survived:         1,
		MutationScore:    0.5,
		PseudoTested:     1,
		Candidates:       2,
		CandidateWallMS:  150,
		WallMS:           50,
		CoveredFunctions: 1,
		ProvenFunctions:  1,
	}
	if r.Summary != want {
		t.Errorf("Summary = %+v, want %+v", r.Summary, want)
	}
}

func TestSummarizeWithoutMutationLeavesMutationFieldsZero(t *testing.T) {
	r := &Report{Findings: []Finding{{Rule: "VX001"}}, Passes: []Pass{{WallMS: 7}}}
	r.Summarize()
	want := Summary{Findings: 1, WallMS: 7}
	if r.Summary != want {
		t.Errorf("Summary = %+v, want %+v", r.Summary, want)
	}
}

func TestSummarizeWithNoDetectionsOrSurvivorsScoresZero(t *testing.T) {
	r := &Report{Mutation: &Mutation{Mutants: []Mutant{{Status: NotCovered}}}}
	r.Summarize()
	if r.Summary.MutationScore != 0 || r.Summary.Mutants != 1 {
		t.Errorf("Summary = %+v, want score 0 and 1 mutant", r.Summary)
	}
}

func TestSummarizeCountsMutantsWithoutVerdict(t *testing.T) {
	r := &Report{Mutation: &Mutation{
		Packages: []PackageResult{{Path: "p/bad", Errors: []string{"build failed"}}, {Path: "p/ok"}},
		Mutants: []Mutant{
			{Package: "p/bad", Status: CompileError},
			{Package: "p/bad", Status: Skipped},
			{Package: "p/ok", Status: Skipped},
			{Package: "p/ok", Status: Killed},
		},
	}}
	r.Summarize()
	if r.Mutation.NoVerdict != 2 || r.Summary.NoVerdict != 2 || r.Summary.ErroredPackages != 1 {
		t.Errorf("no verdict = %d, summary = %+v", r.Mutation.NoVerdict, r.Summary)
	}
}
