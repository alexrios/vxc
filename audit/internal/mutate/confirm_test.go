package mutate

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestMajorityOfVotes(t *testing.T) {
	for _, c := range []struct {
		votes []report.Status
		want  report.Status
	}{
		{[]report.Status{report.TimedOut, report.TimedOut}, report.TimedOut},
		{[]report.Status{report.TimedOut, report.Killed, report.Killed}, report.Killed},
		{[]report.Status{report.TimedOut, report.Killed, report.Survived}, report.Unstable},
	} {
		if got := majority(c.votes); got != c.want {
			t.Errorf("%v: %s, want %s", c.votes, got, c.want)
		}
	}
}

func TestTimedOutMutantIsConfirmedAloneAndKeepsItsVotes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/hang", ".")
	opts := Options{Root: root, Jobs: 2, Selection: "cover", MinTimeout: 300 * time.Millisecond, TimeoutFactor: 10}
	res, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Function != "Step" || m.Operator != engine.Extreme {
			continue
		}
		if m.Status != report.TimedOut || len(m.Votes) != 2 || m.Votes[0] != report.TimedOut || m.Votes[1] != report.TimedOut {
			t.Fatalf("Step: status %s votes %v, want timed_out with two timed_out votes", m.Status, m.Votes)
		}
		return
	}
	t.Fatal("no extreme mutant of Step")
}
