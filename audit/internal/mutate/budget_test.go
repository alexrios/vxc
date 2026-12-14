package mutate

import (
	"context"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestOrderByValueRunsChangedFirstThenCheapest(t *testing.T) {
	items := []costed{
		{changed: false, cost: 1 * time.Second},
		{changed: true, cost: 5 * time.Second},
		{changed: false, cost: 2 * time.Second},
		{changed: true, cost: 3 * time.Second},
		{changed: false, cost: 1 * time.Second},
	}
	got := orderByValue(items)
	want := []int{3, 1, 0, 4, 2}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestFitsBudgetStopsWhenTheNextMutantCannotFinish(t *testing.T) {
	now := time.Unix(1000, 0)
	deadline := now.Add(10 * time.Second)
	cases := []struct {
		name     string
		deadline time.Time
		cost     time.Duration
		want     bool
	}{
		{"no budget", time.Time{}, time.Hour, true},
		{"fits with room", deadline, 4 * time.Second, true},
		{"fits exactly", deadline, 10 * time.Second, true},
		{"one tick over", deadline, 10*time.Second + 1, false},
		{"deadline passed", now.Add(-time.Second), 0, false},
	}
	for _, c := range cases {
		if got := fitsBudget(now, c.deadline, c.cost); got != c.want {
			t.Errorf("%s: fitsBudget = %t, want %t", c.name, got, c.want)
		}
	}
}

func TestHoldsBackOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &pkgRun{opts: Options{Deadline: time.Now().Add(time.Hour)}, mod: &modRun{}}
	if p.holdsBack(ctx, task{}) {
		t.Fatal("a live context with an hour left must not hold back")
	}
	cancel()
	if !p.holdsBack(ctx, task{}) {
		t.Fatal("a cancelled context must hold back")
	}
}

func TestMarkUnrunCountsAndScoresOnlyRunMutants(t *testing.T) {
	out := &report.Mutation{Mutants: []report.Mutant{
		{Status: report.Killed},
		{Status: report.Skipped},
		{Status: ""},
		{Status: report.Survived},
	}}
	markUnrun(out, 90*time.Second, 1, false)
	b := out.Budget
	if b == nil || !b.Partial || b.Planned != 4 || b.Skipped != 2 || b.Run != 2 || b.BudgetMS != 90000 {
		t.Fatalf("budget = %+v", b)
	}
	if out.Mutants[2].Status != report.Skipped {
		t.Fatalf("unrun mutant status = %q", out.Mutants[2].Status)
	}
	whole := &report.Mutation{Mutants: []report.Mutant{{Status: report.Killed}}}
	markUnrun(whole, time.Minute, 0, false)
	if whole.Partial() {
		t.Fatal("a budgeted run that finished everything is not partial")
	}
}

func TestFairSliceGivesEachRemainingPackageAnEqualShareOfWhatIsLeft(t *testing.T) {
	now := time.Unix(1000, 0)
	deadline := now.Add(100 * time.Second)
	cases := []struct {
		name     string
		deadline time.Time
		left     int
		want     time.Time
	}{
		{"no budget", time.Time{}, 4, time.Time{}},
		{"one package takes it all", deadline, 1, deadline},
		{"four packages", deadline, 4, now.Add(25 * time.Second)},
		{"past the deadline", now.Add(-time.Second), 3, now.Add(-time.Second)},
	}
	for _, c := range cases {
		if got := fairSlice(now, c.deadline, c.left); !got.Equal(c.want) {
			t.Errorf("%s: slice = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEveryPackageRunsAtLeastOneTaskWhateverItsSliceHolds(t *testing.T) {
	now := time.Now()
	p := &pkgRun{opts: Options{Deadline: now.Add(time.Hour)}, slice: now.Add(-time.Second), mod: &modRun{}}
	if p.holdsBack(t.Context(), task{}) {
		t.Error("the first task of a package was held back by an exhausted slice")
	}
	if !p.holdsBack(t.Context(), task{}) {
		t.Error("the second task ran past an exhausted slice")
	}
	p = &pkgRun{opts: Options{Deadline: now.Add(-time.Second)}, mod: &modRun{}}
	if !p.holdsBack(t.Context(), task{}) {
		t.Error("a task ran past the budget")
	}
}

func TestALightPackageGetsVerdictsWhenAHeavyOneExhaustsTheBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/budgetpair", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Deadline: time.Now().Add(12 * time.Second)}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var light, lightWithVerdict, heavyUnrun int
	for _, m := range res.Mutants {
		switch {
		case strings.HasSuffix(m.Package, "/light"):
			light++
			if m.Status == report.Killed || m.Status == report.Survived {
				lightWithVerdict++
			}
		case m.Status == report.Skipped || m.Status == report.Unverified:
			heavyUnrun++
		}
		if m.Status == report.Unverified && m.Reason != "budget" {
			t.Errorf("unverified mutant %d has reason %q", m.ID, m.Reason)
		}
		if m.Status == report.Unverified && len(m.KilledBy) > 0 && m.Votes != nil {
			t.Errorf("unverified mutant %d carries votes", m.ID)
		}
	}
	if light == 0 || lightWithVerdict != light {
		t.Errorf("light package: %d mutants, %d with a verdict", light, lightWithVerdict)
	}
	if heavyUnrun == 0 {
		t.Error("the heavy package finished inside the budget, the fixture proves nothing")
	}
}

func TestAMutantWhoseVerificationDidNotFitTheBudgetIsUnverifiedNeverKilledOrSurvived(t *testing.T) {
	p := &pkgRun{
		opts:      Options{Deadline: time.Now().Add(-time.Second), Recheck: RecheckAll},
		mod:       &modRun{walls: map[testID]time.Duration{}, procs: map[testID]time.Duration{}},
		mutants:   []report.Mutant{{Status: report.Killed}, {Status: report.Survived}, {Status: report.TimedOut}, {Status: report.NotCovered}},
		hit:       make([]bool, 4),
		covering:  [][]testID{{{Pkg: "p", Name: "A"}}, {{Pkg: "p", Name: "A"}}, {{Pkg: "p", Name: "A"}}, nil},
		killedBy:  make([][]testID, 4),
		contended: map[int]bool{0: true},
		pkg:       golist.Package{ImportPath: "p"},
		result:    report.PackageResult{Killed: 1, Survived: 1, TimedOut: 1, NotCovered: 1},
	}
	for i := 0; i < 3; i++ {
		if !p.holdVerify(i, nil) {
			t.Fatalf("mutant %d: a verification past the deadline was admitted", i)
		}
	}
	p.settleUnverified()
	for i := 0; i < 3; i++ {
		m := p.mutants[i]
		if m.Status != report.Unverified || m.Reason != "budget" {
			t.Errorf("mutant %d is %s (%q), want unverified for budget", i, m.Status, m.Reason)
		}
		if m.Suspect == "" || m.Suspect == "other" {
			t.Errorf("mutant %d unverified without a suspect reason (%q)", i, m.Suspect)
		}
	}
	if p.result.Unverified != 3 || p.result.Killed != 0 || p.result.Survived != 0 || p.result.TimedOut != 0 {
		t.Errorf("counts = %+v", p.result)
	}
	if p.mutants[3].Status != report.NotCovered {
		t.Errorf("a mutant that needed no verification changed to %s", p.mutants[3].Status)
	}
}

func TestACleanKillByADeterministicTestIsNeverUnverifiedUnderBudgetPressure(t *testing.T) {
	id := testID{Pkg: "p", Name: "TestAdd"}
	p := &pkgRun{
		opts:      Options{Deadline: time.Now().Add(-time.Second), Recheck: RecheckTargeted},
		mod:       &modRun{walls: map[testID]time.Duration{id: time.Second}, procs: map[testID]time.Duration{}, byPath: map[string]*pkgRun{}},
		mutants:   []report.Mutant{{Status: report.Killed}, {Status: report.Survived}},
		hit:       make([]bool, 2),
		covering:  [][]testID{{id}, {id}},
		killedBy:  [][]testID{{id}, nil},
		contended: map[int]bool{},
		pkg:       golist.Package{ImportPath: "p"},
	}
	if p.killNeedsRecheck(0) {
		t.Fatal("a clean kill by a deterministic test asked for a recheck")
	}
	if p.survivorNeedsRecheck(1) {
		t.Fatal("a survivor covered only by deterministic tests asked for a recheck")
	}
	if err := p.recheckSettled(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.settleUnverified()
	if p.mutants[0].Status != report.Killed || p.mutants[1].Status != report.Survived {
		t.Fatalf("statuses = %s, %s", p.mutants[0].Status, p.mutants[1].Status)
	}
}

func TestReadsOutsideTestdataMakeATestSuspect(t *testing.T) {
	lit := func(s string) []ast.Expr {
		return []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)}}
	}
	cases := []struct {
		path, name string
		args       []ast.Expr
		want       bool
	}{
		{"os", "ReadFile", lit("testdata/a.json"), false},
		{"os", "ReadFile", lit("/var/state"), true},
		{"os", "Getenv", lit("HOME"), true},
		{"os", "Getpid", nil, false},
		{"strings", "ReadFile", lit("x"), false},
	}
	for _, c := range cases {
		if got := readsOutsideTestdata(c.path, c.name, c.args); got != c.want {
			t.Errorf("%s.%s: suspect = %v, want %v", c.path, c.name, got, c.want)
		}
	}
}

func TestASlowMutantThatPassedIsSurvivedWithoutASoloRecheckAndASlowOneThatFailedIsRechecked(t *testing.T) {
	id := testID{Pkg: "p", Name: "TestAdd"}
	newRun := func() *pkgRun {
		return &pkgRun{
			opts:     Options{Recheck: RecheckTargeted},
			mod:      &modRun{walls: map[testID]time.Duration{}, procs: map[testID]time.Duration{}, byPath: map[string]*pkgRun{}},
			mutants:  make([]report.Mutant, 2),
			hit:      make([]bool, 2),
			covering: [][]testID{{id}, {id}},
			killedBy: make([][]testID, 2),
			pkg:      golist.Package{ImportPath: "p"},
		}
	}
	p := newRun()
	p.settle(0, []taskResult{{wall: time.Second, contended: true}})
	if p.mutants[0].Status != report.Survived || p.contended[0] || p.contendedSurvivor(0) {
		t.Fatalf("slow survivor: status %s, contended %v", p.mutants[0].Status, p.contended[0])
	}
	p.settle(1, []taskResult{{wall: time.Second, killed: true, contended: true, signal: true, killers: []testID{id}}})
	if p.mutants[1].Status != report.Killed || !p.contended[1] {
		t.Fatalf("slow kill: status %s, contended %v", p.mutants[1].Status, p.contended[1])
	}
	if !p.killNeedsRecheck(1) {
		t.Fatal("a kill made under contention with a signal must be verified alone")
	}
	p.settle(0, []taskResult{{wall: time.Second, timedOut: true, contended: true}})
	if !p.contended[0] {
		t.Fatal("a slow timeout must be verified alone")
	}
}
