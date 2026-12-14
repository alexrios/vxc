package mutate

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
	"time"
)

func scripted(results ...taskResult) (*pkgRun, *int) {
	calls := 0
	p := &pkgRun{rerunHook: func(task) taskResult {
		r := results[min(calls, len(results)-1)]
		calls++
		return r
	}}
	return p, &calls
}

func TestAKillSeenOnlyUnderLoadIsRerunUntilACleanRunDecides(t *testing.T) {
	loaded := taskResult{killed: true, contended: true, signal: true, wall: time.Millisecond}
	clean := taskResult{wall: time.Millisecond}
	p, calls := scripted(loaded, loaded, clean)
	out := p.rerunClean(t.Context(), 0, []task{{}})
	if out.killed || *calls != 3 {
		t.Fatalf("killed=%v after %d runs, want survived after 3", out.killed, *calls)
	}
}

func TestAKillOnACleanRunIsNotRerun(t *testing.T) {
	p, calls := scripted(taskResult{killed: true})
	out := p.rerunClean(t.Context(), 0, []task{{}})
	if !out.killed || *calls != 1 {
		t.Fatalf("killed=%v after %d runs, want killed after 1", out.killed, *calls)
	}
}

func TestLoadedKillRerunsAreBounded(t *testing.T) {
	p, calls := scripted(taskResult{killed: true, contended: true})
	out := p.rerunClean(t.Context(), 0, []task{{}})
	if !out.killed || *calls != cleanKillAttempts || out.runs != cleanKillAttempts {
		t.Fatalf("killed=%v calls=%d runs=%d, want killed after %d", out.killed, *calls, out.runs, cleanKillAttempts)
	}
}

func TestAKillOverAClockSuspectCoveringTestIsVotedAndRecheckedSerially(t *testing.T) {
	id := testID{Pkg: "p", Name: "TestClock"}
	m := &modRun{}
	p := &pkgRun{mod: m, nondet: map[string]bool{"TestClock": true}, covering: [][]testID{{id}}, killedBy: [][]testID{{{Pkg: "p", Name: "TestOther"}}}}
	m.byPath = map[string]*pkgRun{"p": p}
	if !p.needsVotes(0, report.Killed) {
		t.Fatal("kill over a suspect covering test must be voted")
	}
}
