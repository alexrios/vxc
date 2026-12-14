package mutate

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestTheFinalVerifyPassOnlyRevisitsWhatTheFirstPassHeldBack(t *testing.T) {
	p := &pkgRun{}
	if p.deferredOut(3) {
		t.Fatal("the first pass defers nothing")
	}
	p.restrict = map[int]bool{}
	if !p.deferredOut(3) {
		t.Fatal("a mutant the first pass settled was offered to the final pass again")
	}
	p.restrict[3] = true
	if p.deferredOut(3) || !p.deferredOut(4) {
		t.Fatal("only the held mutants belong to the final pass")
	}
}

func TestConfirmSurvivorsSkipsEverySurvivorTheFirstPassAlreadyConfirmed(t *testing.T) {
	p := &pkgRun{
		opts:     Options{ConfirmSurvivors: true, Selection: "cover"},
		mutants:  []report.Mutant{{Status: report.Survived}, {Status: report.Survived}},
		hit:      make([]bool, 2),
		restrict: map[int]bool{},
	}
	if err := p.confirmSurvivors(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.result.SurvivorsRerun != 0 {
		t.Fatalf("%d survivors were rerun by the final pass", p.result.SurvivorsRerun)
	}
}
