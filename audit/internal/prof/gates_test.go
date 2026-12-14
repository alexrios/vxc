package prof

import (
	"context"
	"testing"
	"time"
)

func TestGatesBuildAheadOfRunsAndSerializeExactProcesses(t *testing.T) {
	g := newGates(Options{Jobs: 1})
	if cap(g.run) != 1 || cap(g.build) < 2 || cap(g.exact) != 1 {
		t.Fatalf("widths: run %d build %d exact %d", cap(g.run), cap(g.build), cap(g.exact))
	}
	if h := newGates(Options{Jobs: 4, NoAlloc: true}); h.exact != nil || cap(h.run) != 4 {
		t.Errorf("a cpu run serialized its processes: exact %v run %d", h.exact, cap(h.run))
	}
}

func TestHoldBlocksUntilTheHolderReleases(t *testing.T) {
	ctx := withGates(t.Context(), newGates(Options{Jobs: 1}))
	release := holdExact(ctx)
	got := make(chan struct{})
	go func() {
		defer close(got)
		holdExact(ctx)()
	}()
	select {
	case <-got:
		t.Fatal("a second exact process started while the first held the gate")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	release()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the gate stayed closed after release")
	}
}

func TestHoldWithoutGatesNeverBlocks(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	holdRun(ctx)()
	holdBuild(ctx)()
}

func TestSplitCPUsKeepsExactAndStableOnDisjointCores(t *testing.T) {
	e, s, g := splitCPUs([]int{12, 13, 14, 15})
	if e != "12,13" || s != "14,15" || cap(g) != 2 {
		t.Errorf("four cpus: %q %q %d", e, s, cap(g))
	}
	e, s, g = splitCPUs([]int{5, 9, 11})
	if e != "5,9" || s != "11" || cap(g) != 1 {
		t.Errorf("three cpus: %q %q %d", e, s, cap(g))
	}
	if e, s, g := splitCPUs([]int{3}); e != "" || s != "" || g != nil {
		t.Errorf("one cpu was split: %q %q", e, s)
	}
	if len(allowedCPUs()) == 0 {
		t.Errorf("no allowed cpus read")
	}
}
