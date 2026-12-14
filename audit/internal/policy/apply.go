package policy

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

// Verdict is the gate result: Fail with its Reasons, the items waived and the baseline entries fixed since the baseline.
type Verdict struct {
	Fail        bool     `json:"fail"`
	Reasons     []string `json:"reasons"`
	Waived      int      `json:"waived"`
	Fixed       int      `json:"fixed"`
	NewSurvived int      `json:"new_survived"`
	NewFindings int      `json:"new_findings"`
}

// Apply removes waived items from r, refreshes its summary and judges it.
// With a baseline only new items fail the run and MinScore and MaxSurvived are not checked.
func Apply(p Policy, r *report.Report, baseline *Baseline, today time.Time) Verdict {
	v := Verdict{Reasons: []string{}}
	if r == nil {
		return v
	}
	active, expired := p.waivers(today)
	r.Findings = append(r.Findings, expiredFindings(expired)...)
	v.Waived = removeWaived(r, active)
	resummarize(r)
	failing := p.failingFindings(r.Findings)
	if baseline == nil {
		v.Reasons = append(v.Reasons, findingReasons(failing, "")...)
		v.Reasons = append(v.Reasons, p.absoluteReasons(r)...)
	} else {
		v.judgeAgainst(p, r, failing, baseline)
	}
	v.Fail = len(v.Reasons) > 0
	return v
}

func resummarize(r *report.Report) {
	prev := r.Summary
	r.Summarize()
	r.Summary.SavedPerRunMS = prev.SavedPerRunMS
	r.Summary.CostPerRunUSD = prev.CostPerRunUSD
	r.Summary.SavedPerMonthUSD = prev.SavedPerMonthUSD
}

func (p Policy) failingFindings(findings []report.Finding) []report.Finding {
	var out []report.Finding
	for _, f := range findings {
		if p.fails(f) {
			out = append(out, f)
		}
	}
	return out
}

func (p Policy) fails(f report.Finding) bool {
	if len(p.FailOn) == 0 {
		return f.Severity == report.Error
	}
	for _, id := range p.FailOn {
		if strings.EqualFold(id, f.Rule) || strings.EqualFold(id, string(f.Severity)) {
			return true
		}
	}
	return false
}

func (p Policy) absoluteReasons(r *report.Report) []string {
	var out []string
	s := r.Summary
	if p.MinScore != nil && s.Killed+s.Survived > 0 && s.MutationScore < *p.MinScore {
		out = append(out, fmt.Sprintf("mutation score %.4g is below the minimum %.4g", s.MutationScore, *p.MinScore))
	}
	if p.MaxSurvived != nil && s.Survived > *p.MaxSurvived {
		out = append(out, fmt.Sprintf("%d survived mutants exceed the maximum %d", s.Survived, *p.MaxSurvived))
	}
	return out
}

func (v *Verdict) judgeAgainst(p Policy, r *report.Report, failing []report.Finding, b *Baseline) {
	known := toSet(b.Findings)
	var fresh []report.Finding
	for _, f := range failing {
		if !known[Fingerprint(f)] {
			fresh = append(fresh, f)
		}
	}
	v.NewFindings = len(fresh)
	v.Reasons = append(v.Reasons, findingReasons(fresh, "new ")...)
	current := NewBaseline(r)
	v.NewSurvived = len(current.Survived) - len(intersect(current.Survived, b.Survived))
	if p.MaxNewSurvived != nil && v.NewSurvived > *p.MaxNewSurvived {
		v.Reasons = append(v.Reasons, fmt.Sprintf("%d new survived mutants exceed the maximum %d", v.NewSurvived, *p.MaxNewSurvived))
	}
	v.Fixed = (len(b.Survived) - len(intersect(b.Survived, current.Survived))) +
		(len(b.Findings) - len(intersect(b.Findings, current.Findings)))
}

func findingReasons(findings []report.Finding, prefix string) []string {
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Rule]++
	}
	rules := make([]string, 0, len(counts))
	for rule := range counts {
		rules = append(rules, rule)
	}
	sort.Strings(rules)
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		out = append(out, fmt.Sprintf("%s: %d %sfailing findings", rule, counts[rule], prefix))
	}
	return out
}
