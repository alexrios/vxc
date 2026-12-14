package mutate

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestTheMapOrderVoteLeavesToTheStandaloneVoteTheMutantsItWillJudge(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes})
	p.mapOrder = map[int]bool{0: true}
	if err := p.voteMapOrder(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.result.Revoted != 0 || len(p.voted) != 0 {
		t.Fatalf("revoted %d voted %v: a clock-covered survivor was voted before the standalone vote", p.result.Revoted, p.voted)
	}
}

func TestTheContendedKillCheckLeavesToTheStandaloneVoteTheMutantsItWillJudge(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes})
	p.mutants[0].Status = report.Killed
	p.killedBy = [][]testID{{{Pkg: "demo", Name: "TestStamp"}}, nil}
	p.contended = map[int]bool{0: true}
	if err := p.verifyContended(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.result.Revoted != 0 || len(p.soloKilled) != 0 {
		t.Fatalf("revoted %d solo %v: a clock-killed mutant was re-run before the standalone vote", p.result.Revoted, p.soloKilled)
	}
}
