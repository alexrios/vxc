package app

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/cost"
)

func autoOptions(t *testing.T, seconds map[string]float64, tests map[string]map[string]float64) options {
	t.Helper()
	book := cost.Open(t.TempDir(), t.TempDir())
	for pkg, s := range seconds {
		book.Record(pkg, cost.Entry{Seconds: s})
	}
	for pkg, byTest := range tests {
		for name, s := range byTest {
			book.RecordTest(pkg, name, s, true)
		}
	}
	return options{book: func() *cost.Book { return book }}
}

func TestAutoGateRunsWholeWithoutRecordedTime(t *testing.T) {
	o := autoOptions(t, nil, nil)
	if why := o.autoGate(loaded{cacheDir: t.TempDir(), dir: "root"}, []string{"p"}); !strings.Contains(why, "no recorded run") {
		t.Fatalf("got %q", why)
	}
}

func TestAutoGateRunsWholeWhenTheRecordedTimeDoesNotRepayTheAnalysis(t *testing.T) {
	o := autoOptions(t, map[string]float64{"p": 0.5}, nil)
	if why := o.autoGate(loaded{cacheDir: t.TempDir(), dir: "root"}, []string{"p"}); !strings.Contains(why, "does not exceed") {
		t.Fatalf("got %q", why)
	}
}

func TestAutoGateAnalysesWhenTheRecordedTimeRepaysIt(t *testing.T) {
	o := autoOptions(t, map[string]float64{"p": 30}, nil)
	if why := o.autoGate(loaded{cacheDir: t.TempDir(), dir: "root"}, []string{"p"}); why != "" {
		t.Fatalf("got %q", why)
	}
}

func TestAutoGateUsesTheMeasuredAnalysisCost(t *testing.T) {
	ld := loaded{cacheDir: t.TempDir(), dir: "root"}
	o := autoOptions(t, map[string]float64{"p": 3}, nil)
	if why := o.autoGate(ld, []string{"p"}); why != "" {
		t.Fatalf("with the default cost got %q", why)
	}
	writeAnalysisCost(ld.cacheDir, ld.dir, 2e9)
	if why := o.autoGate(ld, []string{"p"}); !strings.Contains(why, "does not exceed") {
		t.Fatalf("with a measured cost of 2s got %q", why)
	}
}

func TestAutoApplyNarrowsOnlyWhereTheSkippedTestsTookTime(t *testing.T) {
	o := autoOptions(t,
		map[string]float64{"slow": 20, "quick": 20, "fresh": 0},
		map[string]map[string]float64{"slow": {"TestA": 0.1, "TestB": 19}, "quick": {"TestA": 19, "TestB": 0.01}},
	)
	g := &Granular{Tests: map[string][]string{"slow": {"TestA"}, "quick": {"TestA"}, "fresh": {"TestA"}}, Build: []string{"gone"}}
	o.autoApply(g, []string{"slow", "quick", "fresh", "gone"}, true)
	if _, ok := g.Tests["slow"]; !ok {
		t.Errorf("slow skips 19s and must stay narrowed: %v", g.Auto["slow"])
	}
	if _, ok := g.Tests["quick"]; ok {
		t.Errorf("quick skips 0.01s and must run whole: %v", g.Auto["quick"])
	}
	if _, ok := g.Tests["fresh"]; ok || !strings.Contains(g.Auto["fresh"], "no recorded run") {
		t.Errorf("fresh has no history and must run whole: %v", g.Auto["fresh"])
	}
	if len(g.Build) != 0 || !strings.Contains(g.Auto["gone"], "no recorded run") {
		t.Errorf("gone has no history and must not be compile-only: %v %v", g.Build, g.Auto["gone"])
	}
}

func TestGuardRunsWholeWhenTheExpectedSavingDoesNotRepayTheAnalysis(t *testing.T) {
	ld := loaded{cacheDir: t.TempDir(), dir: "root"}
	o := autoOptions(t, map[string]float64{"p": 10}, nil)
	writeGuard(ld.cacheDir, ld.dir, guardState{cost: 1, share: 0.05})
	if why := o.guardWhy(ld, []string{"p"}); !strings.Contains(why, "does not exceed") {
		t.Fatalf("10s recorded with 5%% skipped against a 1s analysis got %q", why)
	}
	writeGuard(ld.cacheDir, ld.dir, guardState{cost: 1, share: 0.5})
	if why := o.guardWhy(ld, []string{"p"}); why != "" {
		t.Fatalf("10s recorded with 50%% skipped against a 1s analysis got %q", why)
	}
}

func TestGuardSelectsWhenNothingIsRecorded(t *testing.T) {
	o := autoOptions(t, nil, nil)
	if why := o.guardWhy(loaded{cacheDir: t.TempDir(), dir: "root"}, []string{"p"}); why != "" {
		t.Fatalf("got %q", why)
	}
}

func TestGuardLearnsFromWhatSelectionsSkippedAndRecoversWhileSkipping(t *testing.T) {
	ld := loaded{cacheDir: t.TempDir(), dir: "root"}
	writeGuard(ld.cacheDir, ld.dir, guardState{cost: 1, share: 0.5})
	noteSaving(ld.cacheDir, ld.dir, 0)
	if g := readGuard(ld.cacheDir, ld.dir); g.share != 0.25 || g.cost != 1 {
		t.Fatalf("after a selection that skipped nothing: %+v", g)
	}
	noteSaving(ld.cacheDir, ld.dir, 0)
	noteSaving(ld.cacheDir, ld.dir, 0)
	low := readGuard(ld.cacheDir, ld.dir).share
	noteSkip(ld.cacheDir, ld.dir)
	if got := readGuard(ld.cacheDir, ld.dir).share; got <= low {
		t.Fatalf("a skipped selection must move the share back toward the prior: %v then %v", low, got)
	}
}
