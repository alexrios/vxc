package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/compat"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestPeerRunsJudgeRandomTestsByVotesAndVerifyStandaloneUnlessTheCallerChose(t *testing.T) {
	got := peerDefaults([]string{"-mutate", "./..."})
	if !slices.Equal(got, []string{"-verdict", "votes", "-verify-standalone", "-mutate", "./..."}) {
		t.Fatalf("defaults = %v", got)
	}
	kept := peerDefaults([]string{"-verdict=exact", "./..."})
	if slices.Contains(kept, "votes") || !slices.Contains(kept, "-verify-standalone") {
		t.Fatalf("caller verdict overridden: %v", kept)
	}
}

func TestAMutantSomeRunKilledIsNeverErroredInCompatOutput(t *testing.T) {
	cases := []struct {
		m    report.Mutant
		want compat.Status
	}{
		{report.Mutant{Status: report.Unstable, Votes: []report.Status{report.Survived, report.Killed}}, compat.Killed},
		{report.Mutant{Status: report.Unstable, Votes: []report.Status{report.Killed, report.Survived}}, compat.Killed},
		{report.Mutant{Status: report.Nondeterministic, NondeterministicBy: []string{"TestX"}}, compat.Killed},
		{report.Mutant{Status: report.Nondeterministic, KilledBy: []string{"TestX"}}, compat.Killed},
		{report.Mutant{Status: report.Nondeterministic}, compat.Errored},
		{report.Mutant{Status: report.Survived, Votes: []report.Status{report.Killed}}, compat.Lived},
	}
	for _, c := range cases {
		if got := compatStatusOf(c.m); got != c.want {
			t.Errorf("%+v: got %d, want %d", c.m, got, c.want)
		}
	}
	if got := compatError(compat.Errored, report.Nondeterministic); !strings.HasPrefix(got, "nondeterministic") {
		t.Errorf("error = %q", got)
	}
	if got := compatError(compat.Killed, report.Nondeterministic); got != "" {
		t.Errorf("killed error = %q", got)
	}
}
