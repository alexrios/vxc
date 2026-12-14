package mutate

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestPruneSample(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixture(t, ".")
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Prune: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	pr := res.Prune
	if !res.Matrix || pr == nil || !pr.Proven || pr.VerifiedMutants != 1 || pr.StillKilled != 1 {
		t.Fatalf("prune = %+v", pr)
	}
	if pr.Operator != "extreme" {
		t.Errorf("operator = %q", pr.Operator)
	}
	var kept []string
	for _, k := range pr.Kept {
		kept = append(kept, k.Name)
	}
	if len(kept) != 2 || !slices.Contains(kept, "TestClamp") {
		t.Fatalf("kept = %v", kept)
	}
	removedAdd := 0
	var removed []string
	for _, r := range pr.Removed {
		removed = append(removed, r.Name)
		if strings.HasPrefix(r.Name, "TestAdd") {
			removedAdd++
		}
	}
	if removedAdd != 1 || len(removed) != 1 {
		t.Errorf("removed = %v", removed)
	}
	if pr.WallAfterMS > pr.WallBeforeMS {
		t.Errorf("wall after %d > before %d", pr.WallAfterMS, pr.WallBeforeMS)
	}
	var candidates []string
	for _, c := range res.Candidates {
		candidates = append(candidates, c.Test)
		if c.Reason != removedReason {
			t.Errorf("reason = %q", c.Reason)
		}
	}
	slices.Sort(candidates)
	slices.Sort(removed)
	if !slices.Equal(candidates, removed) {
		t.Errorf("candidates %v != removed %v", candidates, removed)
	}
}

func TestPruneKeepsBoundaryTest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/edge", "./...")
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Prune: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	pr := res.Prune
	if pr == nil || !pr.Proven || pr.Operator != "extreme" {
		t.Fatalf("prune = %+v", pr)
	}
	var kept, removed []string
	for _, k := range pr.Kept {
		kept = append(kept, k.Name)
	}
	for _, r := range pr.Removed {
		removed = append(removed, r.Name)
	}
	if !slices.Contains(kept, "TestClassifyBoundary") || len(kept) != 2 || len(removed) != 1 || removed[0] == "TestClassifyBoundary" {
		t.Errorf("kept %v removed %v", kept, removed)
	}
	for _, r := range res.Tests {
		if r.IsolatedMS < r.WallMS {
			t.Errorf("%s isolated %d < in-process %d", r.Name, r.IsolatedMS, r.WallMS)
		}
	}
}

func TestPruneNeedsCoverSelection(t *testing.T) {
	_, err := normalize(Options{Root: ".", Prune: true, Selection: "all"})
	if err == nil {
		t.Fatal("prune with selection all must fail")
	}
}

func TestParseElapsedTakesTopLevelOnly(t *testing.T) {
	out := []byte("=== RUN   TestA\n=== RUN   TestA/sub\n    --- PASS: TestA/sub (0.30s)\n--- PASS: TestA (0.42s)\n--- FAIL: TestB (1.00s)\n")
	got := parseElapsed(out)
	if len(got) != 2 || got["TestA"].Milliseconds() != 420 || got["TestB"].Milliseconds() != 1000 {
		t.Errorf("elapsed = %v", got)
	}
}

func TestOracleAgrees(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixture(t, "./...")
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Oracle: 3}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	o := res.Oracle
	if o == nil || o.Checked != 3 || o.Agree != 3 || o.Disagree != 0 || len(o.Mismatches) != 0 {
		t.Fatalf("oracle = %+v", o)
	}
}

func TestFlakySurvivorIsNotReported(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixture(t, "./flaky")
	env := []string{"FLAKY_DIR=" + t.TempDir()}
	res, err := Run(context.Background(), Options{Root: root, Jobs: 1, Selection: "cover", Env: env}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	got := statusByFunction(res)
	want := map[string]report.Status{"Stable": report.Nondeterministic, "Other": report.Nondeterministic, "Double": report.Killed}
	if !maps.Equal(got, want) {
		t.Errorf("statuses = %v, want %v", got, want)
	}
	if pr := res.Packages[0]; pr.Flaky != 1 || pr.Nondeterministic != 2 || pr.Survived != 0 || pr.Killed != 1 {
		t.Errorf("package = %+v", pr)
	}
}

func TestSelfDisagreeingMutantIsUnstableNotKilledOrSurvived(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	for _, jobs := range []int{1, 4} {
		root, pkgs := loadFixtureDir(t, "testdata/unstable", "./...")
		env := []string{"UNSTABLE_DIR=" + t.TempDir()}
		res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Env: env}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		pr := res.Packages[0]
		if pr.Unstable+pr.Nondeterministic == 0 || pr.Killed != 0 || pr.Survived != 0 || pr.TimedOut != 0 {
			t.Errorf("jobs %d: package = %+v, want only unstable verdicts", jobs, pr)
		}
		for _, m := range res.Mutants {
			if m.Status == report.Killed || m.Status == report.Survived {
				t.Errorf("jobs %d: mutant %d printed %s", jobs, m.ID, m.Status)
			}
		}
	}
}

func TestRecheckModesTradeExactnessForSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	cases := []struct {
		mode     string
		unstable bool
	}{{RecheckAll, true}, {RecheckTargeted, true}, {RecheckKills, false}, {RecheckOff, false}}
	for _, c := range cases {
		root, pkgs := loadFixtureDir(t, "testdata/unstable", "./...")
		env := []string{"UNSTABLE_DIR=" + t.TempDir()}
		res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Env: env, Recheck: c.mode}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		pr := res.Packages[0]
		if (pr.Unstable+pr.Nondeterministic > 0) != c.unstable || (!c.unstable && pr.Survived == 0) {
			t.Errorf("recheck %s: package = %+v, want unstable=%v", c.mode, pr, c.unstable)
		}
	}
}

func TestCoverageIsTheUnionOfTwoRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/covflip", "./...")
	env := []string{"COVFLIP_DIR=" + t.TempDir()}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Env: env, Recheck: RecheckOff}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Status == report.NotCovered {
			t.Errorf("mutant %d in %s is not_covered although one coverage run reached it", m.ID, m.Function)
		}
	}
	if len(res.Mutants) == 0 {
		t.Fatal("no mutants")
	}
}

func TestTestsThatReadMutableStateAreNondeterministicWhenTheirOutcomeFlips(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/thirdkill", "./...")
	env := []string{"THIRDKILL_DIR=" + t.TempDir()}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Env: env}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Mutants) == 0 {
		t.Fatal("no mutants")
	}
	for _, m := range res.Mutants {
		if m.Status != report.Nondeterministic || !slices.ContainsFunc(m.NondeterministicBy, func(s string) bool { return strings.Contains(s, "TestDoubleFailsOnTheThirdMutatedRun") }) {
			t.Errorf("mutant %d (%s) is %s by %v, want nondeterministic naming the flipping test", m.ID, m.Package, m.Status, m.NondeterministicBy)
		}
	}
}

func TestParallelTestsWithDeterministicCodeAreNotNondeterministic(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/parallel", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var killed, survived int
	for _, m := range res.Mutants {
		switch m.Status {
		case report.Killed:
			killed++
		case report.Survived:
			survived++
		case report.Nondeterministic:
			t.Errorf("mutant %d in %s is nondeterministic only because its tests call t.Parallel", m.ID, m.Function)
		}
	}
	if killed == 0 || survived == 0 {
		t.Errorf("killed %d survived %d, want both", killed, survived)
	}
}

func TestVotesVerdictRunsRiskyTestsAndNeverReportsNondeterministic(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/thirdkill", "./...")
	env := []string{"THIRDKILL_DIR=" + t.TempDir()}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Env: env, Verdict: VerdictVotes}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var unstable int
	for _, m := range res.Mutants {
		if m.Status == report.Nondeterministic {
			t.Errorf("mutant %d is nondeterministic under -verdict votes", m.ID)
		}
		if strings.Contains(m.Package, "risky") && m.Status == report.Survived {
			t.Errorf("risky mutant %d survived a third killing run", m.ID)
		}
		if m.Status == report.Unstable {
			unstable++
		}
	}
	if unstable == 0 {
		t.Error("no risky mutant came out unstable")
	}
}

func TestOrderDependentKillStaysKilled(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	for _, jobs := range []int{1, 4} {
		root, pkgs := loadFixtureDir(t, "testdata/orderkill", "./...")
		res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all"}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		pr := res.Packages[0]
		if pr.Killed == 0 || pr.Unstable != 0 {
			t.Errorf("jobs %d: package = %+v, want kills that stay killed and no unstable", jobs, pr)
		}
		for _, m := range res.Mutants {
			if m.Status == report.Killed && !slices.ContainsFunc(m.KilledBy, func(n string) bool { return strings.Contains(n, "TestBAfterA") }) {
				t.Errorf("jobs %d: mutant %d killed by %v, want TestBAfterA", jobs, m.ID, m.KilledBy)
			}
		}
	}
}

func loadFixture(t *testing.T, pattern string) (string, []golist.Package) {
	t.Helper()
	return loadFixtureDir(t, "testdata/sample", pattern)
}

func loadFixtureDir(t *testing.T, dir, pattern string) (string, []golist.Package) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{pattern})
	if err != nil {
		t.Fatal(err)
	}
	return root, pkgs
}

func TestMergePruneUnprovenEmptiesRemoved(t *testing.T) {
	out := &report.Mutation{Prune: &report.Prune{Kept: []report.TestRef{}, Removed: []report.TestRef{}, Proven: true}}
	a := &report.Prune{Removed: []report.TestRef{{Name: "A"}}, Proven: true, TimeoutVerified: 1}
	b := &report.Prune{Removed: []report.TestRef{}, Unproven: []report.TestRef{{Name: "B"}}}
	mergePrune(out, a)
	mergePrune(out, b)
	pr := out.Prune
	if pr.Proven || len(pr.Removed) != 0 || len(pr.Unproven) != 2 || pr.TimeoutVerified != 1 {
		t.Fatalf("prune = %+v", pr)
	}
}

func TestTimeoutUsesInProcessTimeAndOverhead(t *testing.T) {
	id := testID{Pkg: "p", Name: "TestA"}
	pkg := &pkgRun{pkg: golist.Package{ImportPath: "p"}, overhead: 300 * time.Millisecond}
	m := &modRun{opts: Options{Selection: "cover", TimeoutFactor: 10, MinTimeout: time.Second}, procs: map[testID]time.Duration{id: 200 * time.Millisecond}}
	if got := m.timeout(stage{pkg: pkg, names: []string{"TestA"}}); got != 2300*time.Millisecond {
		t.Errorf("timeout = %v", got)
	}
	if got := m.timeout(stage{pkg: pkg, names: []string{"Other"}}); got != time.Second {
		t.Errorf("floor timeout = %v", got)
	}
}

func TestPruneRestoresProviderOfOrderDependentTest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/order", "./...")
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Prune: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	pr := res.Prune
	if pr == nil || !pr.Proven || !pr.ReducedVerified {
		t.Fatalf("prune = %+v", pr)
	}
	for _, r := range pr.Removed {
		if r.Name == "TestProvider" {
			t.Errorf("TestProvider removed: %+v", pr.Removed)
		}
	}
	if len(pr.Restored) != 1 || pr.Restored[0].Name != "TestProvider" || pr.Restored[0].ProviderFor != "TestDependent" {
		t.Fatalf("restored = %+v", pr.Restored)
	}
	if len(pr.OrderDependent) != 1 {
		t.Fatalf("order dependent = %+v", pr.OrderDependent)
	}
	d := pr.OrderDependent[0]
	if d.Test != "TestDependent" || !slices.Equal(d.Providers, []string{"TestProvider"}) || !d.AloneFails || d.Evidence == "" {
		t.Errorf("dependent = %+v", d)
	}
}

func TestMergePruneCombinesReducedVerification(t *testing.T) {
	out := &report.Mutation{Prune: &report.Prune{Kept: []report.TestRef{}, Removed: []report.TestRef{}, Proven: true, ReducedVerified: true}}
	mergePrune(out, &report.Prune{Proven: true, ReducedVerified: true, Restored: []report.Restored{{Name: "P"}}})
	mergePrune(out, &report.Prune{Proven: false, ReducedVerified: false})
	if out.Prune.ReducedVerified || len(out.Prune.Restored) != 1 {
		t.Fatalf("prune = %+v", out.Prune)
	}
}

func TestPruneProvesPackageWithBaselineFailingTest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/failing", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 2, Selection: "cover", Prune: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	pr := res.Prune
	if pr == nil || !pr.Proven || !pr.ReducedVerified || len(pr.UnprovenReasons) != 0 {
		t.Fatalf("prune = %+v", pr)
	}
	if len(pr.Removed) != 1 || !strings.HasPrefix(pr.Removed[0].Name, "TestAdd") {
		t.Errorf("removed = %+v", pr.Removed)
	}
}

func TestPruneReportsWhyTheFullSuiteIsNotProven(t *testing.T) {
	red := reduction{verified: true}
	red.reasons = append(red.reasons, "p: the full suite fails before any test is removed (failing: TestX)")
	out := pruneOutcome{reasons: red.reasons}
	m := &modRun{}
	pr := m.pruneReport(out)
	if len(pr.UnprovenReasons) != 1 || !strings.Contains(pr.UnprovenReasons[0], "failing: TestX") {
		t.Fatalf("reasons = %v", pr.UnprovenReasons)
	}
}

func TestSurvivorReasonNamesTheSiteAndItsKiller(t *testing.T) {
	p := &pkgRun{mutants: []report.Mutant{{File: "a.go", Line: 7, Operator: "cond", KilledBy: []string{"TestA", "TestB"}}}}
	got := survivorReason([]siteRef{{p: p, i: 0}}, 40, 3)
	want := "1 of 40 mutants survive the kept tests after 3 rounds (a.go:7 cond killed alone by TestA+TestB)"
	if got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
}

func TestStaticallyRiskyButStableTestsGiveExactVerdicts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/volatile", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var killed, survived int
	for _, m := range res.Mutants {
		switch m.Status {
		case report.Killed:
			killed++
		case report.Survived:
			survived++
		case report.Nondeterministic, report.Unstable:
			t.Errorf("mutant %d in %s is %s, want a verdict: its only covering test is stable", m.ID, m.Function, m.Status)
		}
	}
	if killed == 0 || survived == 0 {
		t.Errorf("killed %d survived %d, want both: %+v", killed, survived, res.Mutants)
	}
}
