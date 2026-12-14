package truth

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// RuleScore counts the true positives, false positives and false negatives of one smell rule.
type RuleScore struct {
	Rule      string
	Severity  report.Severity
	TP        int
	FP        int
	FN        int
	Precision float64
	Recall    float64
}

// Miss is one false positive or false negative of a smell rule, with where it happened.
type Miss struct {
	Kind string
	Rule string
	File string
	Test string
}

// Disagreement is a function whose reported verdict differs from its label.
type Disagreement struct {
	Package  string
	Function string
	Want     string
	Got      string
}

// EquivalentTally counts the legitimate survivors: mutants labelled equivalent, and how many of them survived as expected.
type EquivalentTally struct {
	Total    int
	Survived int
}

// Scores is the full accuracy measurement of one run against its labels.
type Scores struct {
	Rules         []RuleScore
	Misses        []Miss
	Confusion     map[string]map[string]int
	Disagreements []Disagreement
	Equivalent    EquivalentTally
	Unlabeled     []string
}

type smellKey struct{ rule, file, test string }

const missing = "missing"

// Score compares a report with its labels; it is pure and never reads the file system.
func Score(labels Labels, r *report.Report) Scores {
	s := Scores{Confusion: map[string]map[string]int{}}
	s.scoreSmells(labels, r)
	s.scoreMutants(labels, r)
	return s
}

func (s *Scores) scoreSmells(labels Labels, r *report.Report) {
	want := map[smellKey]int{}
	got := map[smellKey]int{}
	severity := map[string]report.Severity{}
	for _, t := range labels.Tests {
		name := t.Name
		if t.Helper {
			name = ""
		}
		for _, rule := range t.Rules {
			want[smellKey{rule, t.File, name}]++
		}
	}
	for _, f := range r.Findings {
		got[smellKey{f.Rule, f.File, f.Test}]++
		severity[f.Rule] = f.Severity
	}
	tally := map[string]*RuleScore{}
	bump := func(rule string) *RuleScore {
		if tally[rule] == nil {
			tally[rule] = &RuleScore{Rule: rule, Severity: severity[rule]}
		}
		return tally[rule]
	}
	for k, w := range want {
		g := got[k]
		hit := min(w, g)
		bump(k.rule).TP += hit
		s.addMisses("FN", k, w-hit, bump(k.rule))
	}
	for k, g := range got {
		hit := min(want[k], g)
		s.addMisses("FP", k, g-hit, bump(k.rule))
	}
	for _, rs := range tally {
		rs.Precision = ratio(rs.TP, rs.TP+rs.FP)
		rs.Recall = ratio(rs.TP, rs.TP+rs.FN)
		s.Rules = append(s.Rules, *rs)
	}
	slices.SortFunc(s.Rules, func(a, b RuleScore) int { return cmp.Compare(a.Rule, b.Rule) })
	slices.SortFunc(s.Misses, func(a, b Miss) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.File, b.File), cmp.Compare(a.Test, b.Test))
	})
}

func (s *Scores) addMisses(kind string, k smellKey, n int, rs *RuleScore) {
	for range n {
		s.Misses = append(s.Misses, Miss{Kind: kind, Rule: k.rule, File: k.file, Test: k.test})
		if kind == "FP" {
			rs.FP++
		} else {
			rs.FN++
		}
	}
}

func ratio(num, den int) float64 {
	if den == 0 {
		return 1
	}
	return float64(num) / float64(den)
}

func (s *Scores) scoreMutants(labels Labels, r *report.Report) {
	got := map[string]report.Status{}
	if r.Mutation != nil {
		for _, m := range r.Mutation.Mutants {
			got[m.Package+"."+m.Function] = m.Status
		}
	}
	labelled := map[string]bool{}
	for _, f := range labels.Functions {
		id := f.Package + "." + f.Function
		labelled[id] = true
		status := string(got[id])
		if status == "" {
			status = missing
		}
		s.recordVerdict(f, status)
	}
	for id := range got {
		if !labelled[id] {
			s.Unlabeled = append(s.Unlabeled, id)
		}
	}
	slices.Sort(s.Unlabeled)
}

func (s *Scores) recordVerdict(f FuncLabel, status string) {
	if f.Verdict == Equivalent {
		s.Equivalent.Total++
		if status == string(report.Survived) {
			s.Equivalent.Survived++
			return
		}
	}
	if s.Confusion[f.Verdict] == nil {
		s.Confusion[f.Verdict] = map[string]int{}
	}
	s.Confusion[f.Verdict][status]++
	if f.Verdict != status {
		s.Disagreements = append(s.Disagreements, Disagreement{Package: f.Package, Function: f.Function, Want: f.Verdict, Got: status})
	}
}

// Failures lists every gate violation: an error rule below full precision, a rule below 0.9 recall, a wrong or unlabelled verdict.
func (s Scores) Failures() []string {
	var out []string
	for _, r := range s.Rules {
		if r.Severity == report.Error && r.Precision < 1 {
			out = append(out, fmt.Sprintf("%s (error) precision %.2f < 1.00: %d false positive(s)", r.Rule, r.Precision, r.FP))
		}
		if r.Recall < 0.9 {
			out = append(out, fmt.Sprintf("%s recall %.2f < 0.90: %d false negative(s)", r.Rule, r.Recall, r.FN))
		}
	}
	for _, d := range s.Disagreements {
		out = append(out, fmt.Sprintf("%s.%s: want %s, got %s", d.Package, d.Function, d.Want, d.Got))
	}
	for _, id := range s.Unlabeled {
		out = append(out, "unlabelled mutant "+id)
	}
	return out
}

// Table renders the scores as text: one row per smell rule, the verdict confusion and every miss.
func (s Scores) Table() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-8s %-8s %4s %4s %4s %9s %7s\n", "rule", "sev", "TP", "FP", "FN", "precision", "recall")
	for _, r := range s.Rules {
		fmt.Fprintf(&b, "%-8s %-8s %4d %4d %4d %9.2f %7.2f\n", r.Rule, r.Severity, r.TP, r.FP, r.FN, r.Precision, r.Recall)
	}
	b.WriteString("\nverdict confusion (label -> reported)\n")
	for _, want := range []string{Killed, Survived, NotCovered} {
		fmt.Fprintf(&b, "%-12s %s\n", want, renderRow(s.Confusion[want]))
	}
	fmt.Fprintf(&b, "equivalent   %d labelled, %d survived as expected (not false positives)\n", s.Equivalent.Total, s.Equivalent.Survived)
	for _, m := range s.Misses {
		fmt.Fprintf(&b, "\n%s %s %s %s", m.Kind, m.Rule, m.File, m.Test)
	}
	return b.String()
}

func renderRow(row map[string]int) string {
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, row[k]))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}
