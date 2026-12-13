package app

import (
	"strings"
	"testing"
	"time"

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
	writeAnalysisStat(ld.cacheDir, ld.dir, analysisStat{cost: 2, yield: 1})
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
	o.autoApply(g, []string{"slow", "quick", "fresh", "gone"}, time.Second, loaded{cacheDir: t.TempDir(), dir: "root"})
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

func TestAutoGateSkipsTheAnalysisWhenTheLastOneSavedNothing(t *testing.T) {
	ld := loaded{cacheDir: t.TempDir(), dir: "root"}
	o := autoOptions(t, map[string]float64{"p": 20}, nil)
	if why := o.autoGate(ld, []string{"p"}); why != "" {
		t.Fatalf("with no history got %q", why)
	}
	writeAnalysisStat(ld.cacheDir, ld.dir, analysisStat{cost: 0.4, yield: 0})
	if why := o.autoGate(ld, []string{"p"}); !strings.Contains(why, "saved 0%") {
		t.Fatalf("after an analysis that saved nothing got %q", why)
	}
	writeAnalysisStat(ld.cacheDir, ld.dir, analysisStat{cost: 0.4, yield: 0.5})
	if why := o.autoGate(ld, []string{"p"}); why != "" {
		t.Fatalf("after an analysis that saved half got %q", why)
	}
}
