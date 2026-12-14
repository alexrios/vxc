package report

// ZeroTimings clears every timing, cache and cost field of r so two runs on the same inputs serialize byte-identically.
func (rep *Report) ZeroTimings() {
	for i := range rep.Passes {
		rep.Passes[i] = Pass{Name: rep.Passes[i].Name, Items: rep.Passes[i].Items}
	}
	rep.Summary.WallMS = 0
	rep.Summary.CandidateWallMS = 0
	rep.Summary.SavedPerRunMS = 0
	rep.Summary.CostPerRunUSD = 0
	rep.Summary.SavedPerMonthUSD = 0
	if rep.Mutation != nil {
		scrubMutation(rep.Mutation)
	}
	for i := range rep.Perf {
		rep.Perf[i].BeforeMS, rep.Perf[i].AfterMS, rep.Perf[i].P = 0, 0, 0
	}
}

func scrubMutation(m *Mutation) {
	m.CacheHits = 0
	for i := range m.Packages {
		p := &m.Packages[i]
		p.BuildMS, p.CoverMS, p.MutateMS, p.Builds, p.Executions = 0, 0, 0, 0, 0
		p.Revoted, p.Revotes, p.RevoteMS, p.Jobs = 0, 0, 0, 0
		p.TaskMS, p.VerifyMS, p.EstimateMS = 0, 0, 0
	}
	for i := range m.Mutants {
		m.Mutants[i].RunMS = 0
		m.Mutants[i].Cached = false
	}
	for i := range m.Tests {
		m.Tests[i].WallMS, m.Tests[i].IsolatedMS = 0, 0
	}
	for i := range m.Candidates {
		m.Candidates[i].WallMS = 0
	}
	if m.Prune != nil {
		scrubPrune(m.Prune)
	}
}

func scrubPrune(p *Prune) {
	p.WallBeforeMS, p.WallAfterMS, p.PackageOverheadMS = 0, 0, 0
	for i := range p.Kept {
		p.Kept[i].WallMS = 0
	}
	for i := range p.Removed {
		p.Removed[i].WallMS = 0
	}
}
