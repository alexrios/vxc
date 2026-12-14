package truth

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func finding(rule string, sev report.Severity, file, test string) report.Finding {
	return report.Finding{Rule: rule, Severity: sev, File: file, Test: test}
}

func mutant(pkg, fn string, st report.Status) report.Mutant {
	return report.Mutant{Package: pkg, Function: fn, Status: st}
}

func TestScoreSmells(t *testing.T) {
	labels := Labels{Tests: []TestLabel{
		{File: "a_test.go", Name: "TestA", Rules: []string{"VXA001"}},
		{File: "a_test.go", Name: "TestB", Rules: []string{"VXA001"}},
		{File: "a_test.go", Name: "TestC"},
		{File: "a_test.go", Name: "settle", Helper: true, Rules: []string{"VXA003"}},
	}}
	r := &report.Report{Findings: []report.Finding{
		finding("VXA001", report.Error, "a_test.go", "TestA"),
		finding("VXA001", report.Error, "a_test.go", "TestC"),
		finding("VXA003", report.Warning, "a_test.go", ""),
		finding("VXA002", report.Error, "a_test.go", "TestC"),
	}}
	s := Score(labels, r)
	got := map[string]RuleScore{}
	for _, rs := range s.Rules {
		got[rs.Rule] = rs
	}
	if rs := got["VXA001"]; rs.TP != 1 || rs.FP != 1 || rs.FN != 1 || rs.Precision != 0.5 || rs.Recall != 0.5 {
		t.Errorf("VXA001 = %+v", rs)
	}
	if rs := got["VXA003"]; rs.TP != 1 || rs.Precision != 1 || rs.Recall != 1 {
		t.Errorf("VXA003 = %+v", rs)
	}
	if rs := got["VXA002"]; rs.FP != 1 || rs.Precision != 0 || rs.Recall != 1 || rs.Severity != report.Error {
		t.Errorf("VXA002 = %+v", rs)
	}
	if len(s.Misses) != 3 {
		t.Errorf("misses = %+v", s.Misses)
	}
}

func TestScoreSmellsCountsDuplicates(t *testing.T) {
	labels := Labels{Tests: []TestLabel{{File: "a_test.go", Name: "TestA", Rules: []string{"VXA003", "VXA003"}}}}
	r := &report.Report{Findings: []report.Finding{finding("VXA003", report.Warning, "a_test.go", "TestA")}}
	s := Score(labels, r)
	if rs := s.Rules[0]; rs.TP != 1 || rs.FN != 1 || rs.FP != 0 {
		t.Errorf("score = %+v", rs)
	}
}

func TestScoreMutants(t *testing.T) {
	labels := Labels{Functions: []FuncLabel{
		{Package: "p", Function: "A", Verdict: Killed},
		{Package: "p", Function: "B", Verdict: Survived},
		{Package: "p", Function: "C", Verdict: Equivalent},
		{Package: "p", Function: "D", Verdict: Equivalent},
		{Package: "p", Function: "E", Verdict: NotCovered},
		{Package: "p", Function: "F", Verdict: Killed},
	}}
	r := &report.Report{Mutation: &report.Mutation{Mutants: []report.Mutant{
		mutant("p", "A", report.Killed),
		mutant("p", "B", report.Killed),
		mutant("p", "C", report.Survived),
		mutant("p", "D", report.Killed),
		mutant("p", "E", report.NotCovered),
		mutant("p", "Z", report.Killed),
	}}}
	s := Score(labels, r)
	if s.Equivalent.Total != 2 || s.Equivalent.Survived != 1 {
		t.Errorf("equivalent = %+v", s.Equivalent)
	}
	if s.Confusion[Survived][string(report.Killed)] != 1 || s.Confusion[Killed][missing] != 1 || s.Confusion[Killed][string(report.Killed)] != 1 {
		t.Errorf("confusion = %v", s.Confusion)
	}
	if len(s.Disagreements) != 3 {
		t.Errorf("disagreements = %+v", s.Disagreements)
	}
	if len(s.Unlabeled) != 1 || s.Unlabeled[0] != "p.Z" {
		t.Errorf("unlabeled = %v", s.Unlabeled)
	}
}

func TestFailures(t *testing.T) {
	clean := Score(Labels{Tests: []TestLabel{{File: "a", Name: "T", Rules: []string{"VXA001"}}}},
		&report.Report{Findings: []report.Finding{finding("VXA001", report.Error, "a", "T")}})
	if f := clean.Failures(); len(f) != 0 {
		t.Errorf("clean run failed: %v", f)
	}
	bad := Score(Labels{Tests: []TestLabel{{File: "a", Name: "T", Rules: []string{"VXA003"}}}},
		&report.Report{Findings: []report.Finding{finding("VXA001", report.Error, "a", "T")}})
	joined := strings.Join(bad.Failures(), "\n")
	for _, want := range []string{"VXA001 (error) precision", "VXA003 recall"} {
		if !strings.Contains(joined, want) {
			t.Errorf("failures missing %q:\n%s", want, joined)
		}
	}
	warn := Score(Labels{}, &report.Report{Findings: []report.Finding{finding("VXA003", report.Warning, "a", "T")}})
	if f := warn.Failures(); len(f) != 0 {
		t.Errorf("warning false positive must not fail the gate: %v", f)
	}
}

func TestTable(t *testing.T) {
	labels := Labels{
		Tests:     []TestLabel{{File: "a", Name: "T", Rules: []string{"VXA001"}}},
		Functions: []FuncLabel{{Package: "p", Function: "A", Verdict: Killed}},
	}
	r := &report.Report{
		Findings: []report.Finding{finding("VXA001", report.Error, "a", "T")},
		Mutation: &report.Mutation{Mutants: []report.Mutant{mutant("p", "A", report.Killed)}},
	}
	out := Score(labels, r).Table()
	for _, want := range []string{"VXA001", "precision", "killed", "killed=1", "equivalent"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestLoadLabelsRejectsUnknownVerdict(t *testing.T) {
	path := t.TempDir() + "/labels.json"
	if err := writeFile(path, `{"functions":[{"package":"p","function":"A","verdict":"maybe"}]}`); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLabels(path); err == nil || !strings.Contains(err.Error(), "unknown verdict") {
		t.Errorf("err = %v", err)
	}
}
