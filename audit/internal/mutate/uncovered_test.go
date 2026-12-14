package mutate

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestMarkUncoveredOnlyAfterCoverageIsKnown(t *testing.T) {
	build := func(done bool) *pkgRun {
		return &pkgRun{
			mutants:      make([]report.Mutant, 3),
			covering:     [][]testID{{{Name: "T"}}, nil, nil},
			coverageDone: done,
		}
	}
	p := build(false)
	p.markUncovered()
	for i, m := range p.mutants {
		if m.Status != "" {
			t.Fatalf("mutant %d marked before coverage: %q", i, m.Status)
		}
	}
	p = build(true)
	p.mutants[2].Status = report.Killed
	p.markUncovered()
	if p.mutants[0].Status != "" || p.mutants[1].Status != report.NotCovered || p.mutants[2].Status != report.Killed {
		t.Fatalf("statuses %q %q %q", p.mutants[0].Status, p.mutants[1].Status, p.mutants[2].Status)
	}
}
