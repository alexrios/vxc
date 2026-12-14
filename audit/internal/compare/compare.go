// Package compare measures what applying vxaudit changed between a before and an after report of one suite.
package compare

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/versatile-sh/vxc/audit/report"
)

const epsilon = 1e-9

// Result is the delta from a before report to an after report; WallSource names how the go test wall was measured.
type Result struct {
	WallSource          string      `json:"wall_source"`
	WallBeforeMS        int64       `json:"wall_before_ms"`
	WallAfterMS         int64       `json:"wall_after_ms"`
	HasMutation         bool        `json:"has_mutation"`
	ScoreBefore         float64     `json:"mutation_score_before"`
	ScoreAfter          float64     `json:"mutation_score_after"`
	KilledBefore        int         `json:"killed_before"`
	KilledAfter         int         `json:"killed_after"`
	SurvivedBefore      int         `json:"survived_before"`
	SurvivedAfter       int         `json:"survived_after"`
	PseudoBefore        int         `json:"pseudo_tested_before"`
	PseudoAfter         int         `json:"pseudo_tested_after"`
	InflationBefore     float64     `json:"coverage_inflation_before"`
	InflationAfter      float64     `json:"coverage_inflation_after"`
	FillerBefore        int         `json:"filler_tests_before"`
	FillerAfter         int         `json:"filler_tests_after"`
	RemovableBefore     int         `json:"removable_tests_before"`
	RemovableAfter      int         `json:"removable_tests_after"`
	FindingsBefore      int         `json:"findings_before"`
	FindingsAfter       int         `json:"findings_after"`
	FixedFindings       int         `json:"findings_fixed"`
	NewFindings         int         `json:"findings_new"`
	UnchangedFindings   int         `json:"findings_unchanged"`
	Rules               []RuleDelta `json:"rules"`
	CostPerRunBefore    float64     `json:"cost_per_run_usd_before"`
	CostPerRunAfter     float64     `json:"cost_per_run_usd_after"`
	SavedPerMonthBefore float64     `json:"saved_per_month_usd_before"`
	SavedPerMonthAfter  float64     `json:"saved_per_month_usd_after"`
}

// RuleDelta counts the findings of one rule that were fixed, introduced or left unchanged.
type RuleDelta struct {
	Rule      string `json:"rule"`
	Fixed     int    `json:"fixed"`
	New       int    `json:"new"`
	Unchanged int    `json:"unchanged"`
}

type findingKey struct {
	rule string
	file string
	test string
}

// Compare returns the delta from before to after; either report may lack a mutation result.
func Compare(before, after *report.Report) Result {
	res := Result{
		HasMutation:         before.Mutation != nil && after.Mutation != nil,
		ScoreBefore:         before.Summary.MutationScore,
		ScoreAfter:          after.Summary.MutationScore,
		KilledBefore:        before.Summary.Killed,
		KilledAfter:         after.Summary.Killed,
		SurvivedBefore:      before.Summary.Survived,
		SurvivedAfter:       after.Summary.Survived,
		PseudoBefore:        before.Summary.PseudoTested,
		PseudoAfter:         after.Summary.PseudoTested,
		InflationBefore:     before.Summary.CoverageInflation,
		InflationAfter:      after.Summary.CoverageInflation,
		FillerBefore:        before.Summary.FillerTests,
		FillerAfter:         after.Summary.FillerTests,
		RemovableBefore:     before.Summary.Candidates,
		RemovableAfter:      after.Summary.Candidates,
		FindingsBefore:      len(before.Findings),
		FindingsAfter:       len(after.Findings),
		CostPerRunBefore:    before.Summary.CostPerRunUSD,
		CostPerRunAfter:     after.Summary.CostPerRunUSD,
		SavedPerMonthBefore: before.Summary.SavedPerMonthUSD,
		SavedPerMonthAfter:  after.Summary.SavedPerMonthUSD,
	}
	res.WallSource, res.WallBeforeMS, res.WallAfterMS = suiteWall(before, after)
	res.Rules = ruleDeltas(before, after)
	for _, d := range res.Rules {
		res.FixedFindings += d.Fixed
		res.NewFindings += d.New
		res.UnchangedFindings += d.Unchanged
	}
	return res
}

// Worse reports whether the after report scores lower on mutation or carries findings the before report did not.
func (r Result) Worse() bool {
	return (r.HasMutation && r.ScoreAfter < r.ScoreBefore-epsilon) || r.NewFindings > 0
}

func suiteWall(before, after *report.Report) (string, int64, int64) {
	if prunes(before) && prunes(after) {
		return "prune", before.Mutation.Prune.WallBeforeMS, after.Mutation.Prune.WallAfterMS
	}
	if before.Mutation == nil && after.Mutation == nil {
		return "none", 0, 0
	}
	return "tests", testsWall(before), testsWall(after)
}

func prunes(r *report.Report) bool {
	return r.Mutation != nil && r.Mutation.Prune != nil
}

func testsWall(r *report.Report) int64 {
	if r.Mutation == nil {
		return 0
	}
	var total int64
	for _, t := range r.Mutation.Tests {
		total += t.WallMS
	}
	return total
}

func ruleDeltas(before, after *report.Report) []RuleDelta {
	b, a := findingCounts(before), findingCounts(after)
	byRule := map[string]*RuleDelta{}
	delta := func(rule string) *RuleDelta {
		d := byRule[rule]
		if d == nil {
			d = &RuleDelta{Rule: rule}
			byRule[rule] = d
		}
		return d
	}
	for k, n := range b {
		d, m := delta(k.rule), a[k]
		d.Fixed += max(n-m, 0)
		d.Unchanged += min(n, m)
	}
	for k, m := range a {
		delta(k.rule).New += max(m-b[k], 0)
	}
	out := make([]RuleDelta, 0, len(byRule))
	for _, d := range byRule {
		out = append(out, *d)
	}
	slices.SortFunc(out, func(x, y RuleDelta) int { return cmp.Compare(x.Rule, y.Rule) })
	return out
}

func findingCounts(r *report.Report) map[findingKey]int {
	counts := make(map[findingKey]int, len(r.Findings))
	for _, f := range r.Findings {
		counts[findingKey{rule: f.Rule, file: relPath(r.Root, f.File), test: f.Test}]++
	}
	return counts
}

func relPath(root, file string) string {
	if root == "" || !filepath.IsAbs(file) {
		return filepath.ToSlash(file)
	}
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}
