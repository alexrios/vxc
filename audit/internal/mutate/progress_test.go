package mutate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

type lineSink struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	lines chan struct{}
}

func newLineSink() *lineSink { return &lineSink{lines: make(chan struct{}, 64)} }

func (s *lineSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.buf.Write(p)
	s.mu.Unlock()
	select {
	case s.lines <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (s *lineSink) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func TestProgressTickRepeatsThePhaseLineWithItsCount(t *testing.T) {
	sink := newLineSink()
	p := newProgress(Options{Progress: sink})
	p.plan(40)
	p.enter("mutants", "mutant runs", 8)
	p.step()
	p.step()
	stop := p.ticker(t.Context(), 5*time.Millisecond)
	defer stop()
	for range 3 {
		select {
		case <-sink.lines:
		case <-time.After(10 * time.Second):
			t.Fatalf("no progress line within 10s: %q", sink.String())
		}
	}
	stop()
	got := sink.String()
	if want := "vxaudit: progress: mutants 2/8 mutant runs, 40 mutants planned"; strings.Count(got, want) < 2 {
		t.Fatalf("progress lines = %q, want the tick to repeat %q", got, want)
	}
}

func TestProgressIsSilentWithoutAWriter(t *testing.T) {
	p := newProgress(Options{})
	if p != nil {
		t.Fatal("a run without a progress writer must carry no tracker")
	}
	p.enter("mutants", "mutant runs", 1)
	p.step()
	p.raise(1)
	p.plan(1)
	p.note("x")
	p.ticker(t.Context(), time.Millisecond)()
}

func TestRunPrintsEveryPhaseOfAMutationRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/multi", "./...")
	sink := newLineSink()
	_, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Progress: sink, ProgressEvery: time.Hour}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	got := sink.String()
	for _, phase := range []string{"progress: rewrite 0/2 packages", "progress: build and baseline 0/2 packages", "progress: mutants 0/0 mutant runs", "progress: verify 0/2 packages"} {
		if !strings.Contains(got, phase) {
			t.Errorf("progress output lacks %q:\n%s", phase, got)
		}
	}
	if !strings.Contains(got, "mutants planned") {
		t.Errorf("progress output never reports the planned mutants:\n%s", got)
	}
}

func TestAutoBudgetAppliesOnceWhenTheRunPlansMoreThanTheLimit(t *testing.T) {
	now := time.Unix(1000, 0)
	opts := Options{Clock: func() time.Time { return now }, AutoBudget: 10 * time.Minute, AutoBudgetOver: 100}
	a := newAutoBudget(opts)
	if _, ok := a.decide(60); ok {
		t.Fatal("60 planned mutants are under the limit of 100")
	}
	deadline, ok := a.decide(60)
	if !ok || !deadline.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("decide = %v %t, want the start plus 10m", deadline, ok)
	}
	now = now.Add(time.Hour)
	if again, _ := a.decide(1000); !again.Equal(deadline) {
		t.Fatalf("a later module moved the deadline to %v", again)
	}
	got := a.applyTo(Options{})
	if !got.Deadline.Equal(deadline) || got.Budget != 10*time.Minute || !got.budgeted() {
		t.Fatalf("applied options = %+v", got)
	}
}

func TestAutoBudgetNeverOverridesAnExplicitBudgetOrIsOff(t *testing.T) {
	clock := func() time.Time { return time.Unix(1000, 0) }
	if newAutoBudget(Options{Clock: clock, AutoBudget: time.Minute, AutoBudgetOver: 1, Deadline: time.Unix(2000, 0)}) != nil {
		t.Error("an explicit budget must win over the default one")
	}
	if newAutoBudget(Options{Clock: clock, AutoBudgetOver: 1}) != nil {
		t.Error("no default budget configured must mean none")
	}
	var a *autoBudget
	if _, ok := a.decide(1 << 20); ok {
		t.Error("a nil default budget applied")
	}
}

func TestBudgetGraceIsBoundedBothWays(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		time.Second:      time.Second,
		2 * time.Minute:  6 * time.Second,
		10 * time.Minute: 15 * time.Second,
	}
	for budget, want := range cases {
		if got := BudgetGrace(budget); got != want {
			t.Errorf("BudgetGrace(%s) = %s, want %s", budget, got, want)
		}
	}
}

func TestPrepDeadlineGivesPreparationHalfTheRemainingBudget(t *testing.T) {
	now := time.Unix(1000, 0)
	m := &modRun{opts: Options{Clock: func() time.Time { return now }, Deadline: now.Add(10 * time.Minute)}}
	end := m.prepDeadline()
	if !end.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("prep deadline = %v", end)
	}
	if m.prepExpired(end) {
		t.Error("preparation expired before its share")
	}
	now = now.Add(5 * time.Minute)
	if !m.prepExpired(end) {
		t.Error("preparation outlived its share")
	}
	none := &modRun{opts: Options{Clock: func() time.Time { return now }}}
	if !none.prepDeadline().IsZero() || none.prepExpired(none.prepDeadline()) {
		t.Error("an unbudgeted run capped its preparation")
	}
}

func TestANoChangeNoteNamesTheRevisionAndHowToRunEverything(t *testing.T) {
	got := noChangeNote("origin/main")
	for _, want := range []string{"origin/main", "-level standard", "-since"} {
		if !strings.Contains(got, want) {
			t.Errorf("note %q lacks %q", got, want)
		}
	}
}

func TestAutoBudgetedRunBoundsItsWallTimeAndStillGivesVerdicts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/budgetpair", "./...")
	sink := newLineSink()
	opts := Options{Root: root, Jobs: 1, Selection: "cover", AutoBudget: 12 * time.Second, AutoBudgetOver: 1, Progress: sink, ProgressEvery: time.Hour}
	start := time.Now()
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 12*time.Second+BudgetGrace(12*time.Second)+30*time.Second {
		t.Errorf("the run took %s under a 12s default budget", took)
	}
	if !res.Partial() || res.Budget == nil || res.Budget.BudgetMS != 12000 {
		t.Fatalf("budget = %+v, want a partial run under 12000ms", res.Budget)
	}
	verdicts := 0
	for _, m := range res.Mutants {
		if m.Status == report.Killed || m.Status == report.Survived {
			verdicts++
		}
	}
	if verdicts == 0 {
		t.Error("the partial run produced no verdict")
	}
	if !strings.Contains(sink.String(), "default budget of 12s applies") {
		t.Errorf("the default budget was applied silently:\n%s", sink.String())
	}
}

func TestABudgetedRunBuildsPackagesOneByOneSoThePreparationCanBeCut(t *testing.T) {
	m := &modRun{opts: Options{Deadline: time.Now().Add(time.Hour)}}
	if got := m.batchBuild(t.Context(), []*pkgRun{{}, {}}); got != nil {
		t.Fatalf("a budgeted run batch-built its packages: %v", got)
	}
}

func TestSourceWeightRanksSmallPackagesBeforeBigOnes(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, size int) {
		if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("x"), size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("small.go", 10)
	write("small_test.go", 10)
	write("big.go", 1000)
	small := &pkgRun{pkg: golist.Package{Dir: dir, GoFiles: []string{"small.go"}, TestGoFiles: []string{"small_test.go"}}}
	big := &pkgRun{pkg: golist.Package{Dir: dir, GoFiles: []string{"big.go", "missing.go"}}}
	if small.sourceWeight() != 20 || small.sourceWeight() >= big.sourceWeight() {
		t.Fatalf("weights small=%d big=%d", small.sourceWeight(), big.sourceWeight())
	}
}

func TestAnUnpreparedPackageIsNeverReportedNotCovered(t *testing.T) {
	p := &pkgRun{coverageDone: true, unprepared: true, mutants: make([]report.Mutant, 2), covering: make([][]testID, 2)}
	p.markUncovered()
	for i, m := range p.mutants {
		if m.Status != "" {
			t.Errorf("mutant %d of a package whose tests never ran got status %q", i, m.Status)
		}
	}
	p.unprepared = false
	p.markUncovered()
	if p.mutants[0].Status != report.NotCovered {
		t.Error("a prepared package with no covering test must still report not_covered")
	}
}
