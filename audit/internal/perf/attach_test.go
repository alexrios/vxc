package perf

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestEvidenceLine(t *testing.T) {
	tests := map[string]struct {
		p    Proof
		want string
	}{
		"significant":  {Proof{BeforeMS: 10, AfterMS: 4, P: 0.0078, Significant: true, TestsPass: true, Runs: 5}, "measured: before 10.0 ms, after 4.0 ms, p=0.0078"},
		"no gain":      {Proof{BeforeMS: 10, AfterMS: 10, P: 0.9, TestsPass: true, Runs: 5}, "measured: no measurable gain"},
		"not measured": {Proof{Note: "no test covers this line"}, ""},
	}
	for name, tt := range tests {
		if got := evidenceLine(tt.p); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

func TestAnnotateAppendsEvidence(t *testing.T) {
	rep := &report.Report{Findings: []report.Finding{{Rule: "VXA200", File: "a.go", Line: 3, Evidence: "static"}}}
	annotate(rep, []Proof{{Rule: "VXA200", File: "a.go", Line: 3, TestsPass: true, Runs: 5}})
	if got := rep.Findings[0].Evidence; got != "static; measured: no measurable gain" {
		t.Errorf("evidence = %q", got)
	}
}

func TestCoveringOfPicksNearestMutant(t *testing.T) {
	m := &report.Mutation{Mutants: []report.Mutant{
		{File: "a.go", Line: 5, Package: "p", Covering: []string{"TestA"}},
		{File: "a.go", Line: 20, Package: "p", Covering: []string{"TestB"}},
	}}
	refs := coveringOf(m)("a.go", 12)
	if len(refs) != 1 || refs[0].Name != "TestA" || refs[0].Package != "p" {
		t.Errorf("refs = %+v", refs)
	}
	if coveringOf(nil) != nil {
		t.Errorf("nil mutation must give a nil callback")
	}
}
