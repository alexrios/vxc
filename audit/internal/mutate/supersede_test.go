package mutate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func supersedeFixture(t *testing.T, opts Options) *pkgRun {
	t.Helper()
	dir := t.TempDir()
	src := "package demo\n\nimport \"time\"\n\nfunc Stamp() int64 { return time.Now().UnixNano() }\n\nfunc Add(a, b int) int { return a + b }\n"
	tests := "package demo\n\nimport \"testing\"\n\nfunc TestStamp(t *testing.T) { _ = Stamp() }\n\nfunc TestAdd(t *testing.T) { _ = Add(1, 2) }\n"
	for name, body := range map[string]string{"demo.go": src, "demo_test.go": tests} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &pkgRun{
		opts:     opts,
		pkg:      golist.Package{ImportPath: "demo", Dir: dir, GoFiles: []string{"demo.go"}, TestGoFiles: []string{"demo_test.go"}},
		tester:   true,
		hasTests: true,
		mutants:  []report.Mutant{{Status: report.Survived}, {Status: report.Survived}},
		hit:      make([]bool, 2),
		covering: [][]testID{{{Pkg: "demo", Name: "TestStamp"}}, {{Pkg: "demo", Name: "TestAdd"}}},
	}
	p.mod = &modRun{pkgs: []*pkgRun{p}, byPath: map[string]*pkgRun{"demo": p}}
	return p
}

func TestTheRecheckLeavesToTheStandaloneVoteWhatTheVoteWillJudge(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes})
	got := p.standaloneSupersedes()
	if !got[0] || got[1] {
		t.Fatalf("superseded %v, want only the survivor covered by the clock test", got)
	}
}

func TestTheRecheckKeepsEverythingWithoutAStandaloneVote(t *testing.T) {
	for _, opts := range []Options{{Verdict: VerdictVotes}, {VerifyStandalone: true}} {
		p := supersedeFixture(t, opts)
		for i, v := range p.standaloneSupersedes() {
			if v {
				t.Fatalf("mutant %d superseded with opts %+v", i, opts)
			}
		}
	}
}

func TestConfirmSurvivorsLeavesTheClockCoveredSurvivorsToTheStandaloneVote(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes, ConfirmSurvivors: true, Selection: "cover"})
	p.covering = [][]testID{{{Pkg: "demo", Name: "TestStamp"}}, {{Pkg: "demo", Name: "TestStamp"}}}
	if err := p.confirmSurvivors(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.result.SurvivorsRerun != 0 {
		t.Fatalf("%d clock-covered survivors were rerun before the standalone vote", p.result.SurvivorsRerun)
	}
}

func TestConfirmTimeoutsLeavesTheClockCoveredTimeoutToTheStandaloneVote(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes, Selection: "cover"})
	p.mutants[0].Status = report.TimedOut
	if err := p.confirmTimeouts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.result.Revoted != 0 {
		t.Fatalf("%d timed-out mutants were confirmed before the standalone vote", p.result.Revoted)
	}
}

func TestAnUnjudgedTimeoutIsStillConfirmed(t *testing.T) {
	p := supersedeFixture(t, Options{VerifyStandalone: true, Verdict: VerdictVotes, Selection: "cover"})
	p.mutants[1].Status = report.Survived
	p.mutants[0].Status = report.Survived
	if err := p.confirmUnjudgedTimeout(t.Context(), 0); err != nil || p.result.Revoted != 0 {
		t.Fatalf("a survivor must not be confirmed as a timeout: %v, revoted %d", err, p.result.Revoted)
	}
}

func randomRecheckFixture(t *testing.T, clock bool) *pkgRun {
	t.Helper()
	dir := t.TempDir()
	body := "package demo\n\nimport (\n\t\"math/rand\"\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestRand(t *testing.T) { _ = rand.Intn(9); _ = Add(1, 2) }\n"
	if clock {
		body += "\nfunc TestRand2(t *testing.T) { _ = rand.Intn(9); _ = time.Now() }\n"
	}
	for name, src := range map[string]string{"demo.go": "package demo\n\nfunc Add(a, b int) int { return a + b }\n", "demo_test.go": body} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &pkgRun{
		opts:       Options{Verdict: VerdictVotes},
		pkg:        golist.Package{ImportPath: "demo", Dir: dir, GoFiles: []string{"demo.go"}, TestGoFiles: []string{"demo_test.go"}},
		mutants:    []report.Mutant{{Status: report.Survived}},
		hit:        make([]bool, 1),
		covering:   [][]testID{{{Pkg: "demo", Name: "TestRand"}}},
		contended:  map[int]bool{},
		nondet:     map[string]bool{},
		flakyTests: map[string]bool{},
	}
	if clock {
		p.covering[0] = append(p.covering[0], testID{Pkg: "demo", Name: "TestRand2"})
	}
	p.mod = &modRun{pkgs: []*pkgRun{p}, byPath: map[string]*pkgRun{"demo": p}}
	return p
}

func TestARandomOnlySurvivorRechecksInParallel(t *testing.T) {
	if p := randomRecheckFixture(t, false); p.recheckNeedsQuiet(0) {
		t.Fatal("a survivor covered only by a random test waited for a quiet machine")
	}
}

func TestARandomSurvivorThatReadsTheClockOrWasContendedStaysSerial(t *testing.T) {
	if p := randomRecheckFixture(t, true); !p.recheckNeedsQuiet(0) {
		t.Fatal("a survivor covered by a clock-reading test was rechecked in parallel")
	}
	p := randomRecheckFixture(t, false)
	p.contended[0] = true
	if !p.recheckNeedsQuiet(0) {
		t.Fatal("a contended survivor was rechecked in parallel")
	}
}
