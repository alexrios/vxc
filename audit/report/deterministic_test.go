package report

import "testing"

func TestZeroTimingsClearsTimingAndCacheFields(t *testing.T) {
	rep := &Report{
		Passes: []Pass{{Name: "list", WallMS: 5, CPUMS: 4, ChildCPUMS: 3, MaxRSSKiB: 2, ChildRSSKiB: 1, Items: 7}},
		Mutation: &Mutation{
			CacheHits: 3,
			Packages:  []PackageResult{{Path: "p", Builds: 2, BuildMS: 9, CoverMS: 8, MutateMS: 7, Executions: 4, Revoted: 2, Revotes: 3, RevoteMS: 5, Killed: 1}},
			Mutants:   []Mutant{{RunMS: 5, Cached: true}},
			Tests:     []TestResult{{Name: "T", WallMS: 6}},
			Prune:     &Prune{WallBeforeMS: 4, WallAfterMS: 3, Kept: []TestRef{{WallMS: 2}}, Removed: []TestRef{{WallMS: 1}}},
		},
		Summary: Summary{WallMS: 5, SavedPerRunMS: 3, CostPerRunUSD: 1, Killed: 2},
	}
	rep.ZeroTimings()
	m := rep.Mutation
	if rep.Passes[0] != (Pass{Name: "list", Items: 7}) || m.CacheHits != 0 || m.Mutants[0].RunMS != 0 || m.Mutants[0].Cached ||
		m.Tests[0].WallMS != 0 || m.Prune.WallBeforeMS != 0 || m.Prune.Kept[0].WallMS != 0 || m.Prune.Removed[0].WallMS != 0 ||
		m.Packages[0].BuildMS != 0 || m.Packages[0].Builds != 0 || m.Packages[0].Executions != 0 || m.Packages[0].Revoted != 0 || m.Packages[0].Revotes != 0 || m.Packages[0].RevoteMS != 0 ||
		rep.Summary.WallMS != 0 || rep.Summary.SavedPerRunMS != 0 || rep.Summary.CostPerRunUSD != 0 {
		t.Errorf("ZeroTimings left run-dependent fields: %+v %+v", rep, m)
	}
	if m.Packages[0].Killed != 1 || rep.Summary.Killed != 2 {
		t.Errorf("ZeroTimings touched stable fields")
	}
}
