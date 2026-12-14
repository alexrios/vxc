package report

func fixture() *Report {
	r := &Report{
		Root: "/repo",
		Findings: []Finding{
			{Rule: "VXA001", Name: "no-assert", Severity: Error, File: "/repo/pkg/a_test.go", Line: 10, Column: 2,
				Test: "TestA", Message: "test asserts nothing", Hint: "add an assertion"},
			{Rule: "VXA002", Name: "sleep", Severity: Warning, File: "/repo/pkg/b_test.go", Line: 5, Column: 1,
				Message: "sleeps for 2s", Hint: "poll instead"},
		},
		Passes: []Pass{{Name: "list", WallMS: 40, CPUMS: 30, ChildCPUMS: 10, MaxRSSKiB: 4096, Items: 1}},
		Mutation: &Mutation{
			Operator: "zero-value-return", Selection: "cover", Matrix: true, CacheHits: 2,
			Packages: []PackageResult{{Path: "ex/pkg", Dir: "/repo/pkg"}},
			Mutants: []Mutant{
				{ID: 1, Function: "Parse", File: "/repo/pkg/parse.go", Line: 12, Status: Survived, Covering: []string{"TestParseA", "TestParseB"}},
				{ID: 2, Function: "Render", File: "/repo/pkg/render.go", Line: 3, Status: Killed},
			},
			Tests: []TestResult{{Package: "ex/pkg", Name: "TestOld", WallMS: 120}, {Package: "ex/pkg", Name: "TestParseA", WallMS: 60000}},
			Candidates: []DeletionCandidate{
				{Package: "ex/pkg", Test: "TestOld", WallMS: 120, Subsumed: []string{"TestParseA"}, Reason: "subsumed by TestParseA"},
			},
			Prune: &Prune{
				Kept:            []TestRef{{Package: "ex/pkg", Name: "TestParseA", WallMS: 60000}},
				Removed:         []TestRef{{Package: "ex/pkg", Name: "TestOld", WallMS: 120}},
				VerifiedMutants: 1, StillKilled: 1, Proven: true, WallBeforeMS: 60120, WallAfterMS: 60000,
			},
		},
	}
	r.Summarize()
	r.ApplyCost(0.06, 1000)
	return r
}
