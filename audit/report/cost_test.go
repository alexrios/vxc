package report

import (
	"math"
	"testing"
)

func TestApplyCostUsesProvenPruneWall(t *testing.T) {
	r := fixture()
	if r.Summary.SavedPerRunMS != 120 {
		t.Errorf("SavedPerRunMS = %d, want 120", r.Summary.SavedPerRunMS)
	}
	if math.Abs(r.Summary.CostPerRunUSD-0.06*60.12/60) > 1e-9 {
		t.Errorf("CostPerRunUSD = %v", r.Summary.CostPerRunUSD)
	}
	if want := 0.12 / 60 * 0.06 * 1000; math.Abs(r.Summary.SavedPerMonthUSD-want) > 1e-9 {
		t.Errorf("SavedPerMonthUSD = %v, want %v", r.Summary.SavedPerMonthUSD, want)
	}
}

func TestApplyCostFallsBackToCandidatesWhenPruneUnproven(t *testing.T) {
	r := fixture()
	r.Mutation.Prune.Proven = false
	r.Mutation.Prune.Removed = nil
	r.ApplyCost(0.06, 1000)
	if r.Summary.SavedPerRunMS != 120 {
		t.Errorf("SavedPerRunMS = %d, want the candidates' 120", r.Summary.SavedPerRunMS)
	}
}

func TestApplyCostWithoutMutationLeavesZeros(t *testing.T) {
	r := &Report{}
	r.Summarize()
	r.ApplyCost(0.06, 1000)
	if r.Summary.CostPerRunUSD != 0 || r.Summary.SavedPerMonthUSD != 0 {
		t.Errorf("summary = %+v", r.Summary)
	}
}
