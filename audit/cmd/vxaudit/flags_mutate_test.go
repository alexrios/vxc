package main

import (
	"io"

	"github.com/versatile-sh/vxc/audit/internal/replay"
	"slices"
	"testing"
)

func TestParseFlagsMutationEnvironment(t *testing.T) {
	o, err := parseFlags([]string{"-mutate", "-tags", "e2e,integration", "-env", "A=1", "-env", "B=two=2", "-setup", "make gen"}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.tags != "e2e,integration" || o.setup != "make gen" || !slices.Equal(o.env, []string{"A=1", "B=two=2"}) {
		t.Errorf("options = %+v", o)
	}
}

func TestParseFlagsRejectsBadEnvironment(t *testing.T) {
	if _, err := parseFlags([]string{"-mutate", "-env", "NOVALUE"}, io.Discard); err == nil {
		t.Error("-env without = accepted")
	}
	if _, err := parseFlags([]string{"-tags", "e2e"}, io.Discard); err == nil {
		t.Error("-tags without -mutate accepted")
	}
}

func TestParseFlagsDefaultsToBoundedParallelMutants(t *testing.T) {
	o, err := parseFlags([]string{"-mutate"}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.jobs != 0 {
		t.Errorf("default -j = %d, want 0 (auto)", o.jobs)
	}
	o, err = parseFlags([]string{"-mutate", "-j", "1"}, io.Discard)
	if err != nil || o.jobs != 1 {
		t.Errorf("-j 1 = %d, %v, want 1", o.jobs, err)
	}
	if replay.DefaultJobs != 1 {
		t.Errorf("replay default jobs = %d, want 1", replay.DefaultJobs)
	}
}
