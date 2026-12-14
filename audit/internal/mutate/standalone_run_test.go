package mutate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func freshKillStatus(t *testing.T, standalone bool) report.Status {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/freshkill", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Verdict: VerdictVotes, VerifyStandalone: standalone}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Function == "Mark" && strings.Contains(m.Original, "seen = true") && m.Operator == "statement-remove" {
			return m.Status
		}
	}
	t.Fatal("fixture has no removal of the seen assignment")
	return ""
}

func TestAKillThatOnlyAFreshProcessReproducesIsJudgedByTheWholeSuiteInNaturalOrder(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if got := freshKillStatus(t, false); got != report.Killed {
			t.Fatalf("without the standalone judge the cheapest test kills it alone: got %s", got)
		}
		if got := freshKillStatus(t, true); got != report.Survived {
			t.Fatalf("with the standalone judge the natural order primes the state and the mutant survives: got %s", got)
		}
	})
}

func clockKillStatus(t *testing.T, standalone bool) report.Status {
	t.Helper()
	got, _ := clockKillRun(t, standalone)
	return got
}

func clockKillRun(t *testing.T, standalone bool) (report.Status, report.PackageResult) {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/clockkill2", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", MinTimeout: 20 * time.Second, Verdict: VerdictVotes, VerifyStandalone: standalone, ConfirmSurvivors: standalone}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Function == "Double" && strings.Contains(m.Original, "*") {
			return m.Status, res.Packages[0]
		}
	}
	t.Fatal("fixture has no arithmetic site in Double")
	return "", report.PackageResult{}
}

func TestASurvivorAClockSensitiveTestKillsOutsideTheSchemataIsJudgedKilled(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if got := clockKillStatus(t, false); got != report.Survived {
			t.Fatalf("under the schemata the timed test steps aside: got %s", got)
		}
		got, sum := clockKillRun(t, true)
		if got != report.Killed {
			t.Fatalf("the standalone natural run kills it: got %s", got)
		}
		if sum.StandaloneJudged == 0 || sum.SurvivorsRerun != 0 {
			t.Fatalf("a survivor the standalone vote judges is not rerun first: judged=%d rerun=%d", sum.StandaloneJudged, sum.SurvivorsRerun)
		}
	})
}

func TestAKilledMutantWhoseStandaloneSourceDoesNotCompileBecomesACompileError(t *testing.T) {
	src := "package demo\n\nfunc g() {}\n\nfunc F(v int) {\n\tok := v > 0\n\tif ok {\n\t\tg()\n\t}\n}\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := golist.Package{ImportPath: "example.com/demo", Name: "demo", Dir: dir, GoFiles: []string{"demo.go"}}
	out := &report.Mutation{}
	for _, s := range rewriteWith(t, src, engine.Everything()).Sites {
		out.Mutants = append(out.Mutants, report.Mutant{Package: pkg.ImportPath, File: "demo.go", Function: s.Function, Line: s.At, Key: s.Key, Operator: s.Operator, Status: report.Killed})
	}
	verifyStandalone(t.Context(), Options{ops: engine.Everything()}, []golist.Package{pkg}, out)
	var broken, kept int
	for _, m := range out.Mutants {
		switch m.Status {
		case report.CompileError:
			broken++
		case report.Killed:
			kept++
		}
	}
	if broken == 0 || kept == 0 {
		t.Fatalf("compile errors = %d, kept kills = %d; want both above zero", broken, kept)
	}
}

func primeKillStatus(t *testing.T, verdict string) report.Status {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/primekill", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Verdict: verdict, ConfirmSurvivors: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Function == "Reset" && m.Operator == "statement-remove" {
			return m.Status
		}
	}
	t.Fatal("fixture has no removal in Reset")
	return ""
}

func TestASurvivorThatAStatePrimingTestOutsideItsCoverageKillsIsKilledInVotesMode(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if got := primeKillStatus(t, ""); got != report.Survived {
			t.Fatalf("covering tests alone cannot see the priming test: got %s", got)
		}
		if got := primeKillStatus(t, VerdictVotes); got != report.Killed {
			t.Fatalf("the whole suite in natural order kills it: got %s", got)
		}
	})
}

func TestAMutantTheVotesLeaveUndecidedIsAlwaysJudgedStandalone(t *testing.T) {
	p := &pkgRun{mutants: []report.Mutant{{Status: report.Nondeterministic}, {Status: report.Unstable}, {Status: report.Survived}, {Status: report.TimedOut}}}
	got := []bool{p.judgedStandalone(0), p.judgedStandalone(1), p.judgedStandalone(3)}
	if !got[0] || !got[1] || !got[2] {
		t.Fatalf("judged = %v, want undecided and timed-out mutants judged", got)
	}
}

func ballotStatus(t *testing.T, pattern string) (report.Status, int) {
	t.Helper()
	return ballotStatusOf(t, pattern, "Add")
}

func ballotStatusOf(t *testing.T, pattern, function string) (report.Status, int) {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/ballots", "./...")
	opts := Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Verdict: VerdictVotes, VerifyStandalone: true, Env: []string{"VXA_GUARD_DIR=" + t.TempDir(), "VXA_PATTERN=" + pattern}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Mutants {
		if m.Function == function && strings.Contains(m.Replacement, "-") {
			return m.Status, res.Packages[0].Executions
		}
	}
	t.Fatal("fixture has no subtraction in " + function)
	return "", 0
}

func TestAMutantTheCleanBinaryKillsHalfOfTheTimeIsUnstableNotKilledOrSurvived(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if got, _ := ballotStatus(t, "kkss"); got != report.Nondeterministic {
			t.Fatalf("a kill rate of one half over many ballots is nondeterministic: got %s", got)
		}
	})
}

func TestAMutantTheCleanBinaryKillsNineteenTimesInTwentyIsKilledWhateverTheLuckOfTheFirstBallots(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		for _, pattern := range []string{"kkkkkkkkkkkkkkkkkkks", "skkkkkkkkkkkkkkkkkk", "kkkkskkkkkkkkkkkkkk"} {
			if got, _ := ballotStatus(t, pattern); got != report.Killed {
				t.Fatalf("pattern %s: got %s, want killed", pattern, got)
			}
		}
	})
}

func TestAMutantTheCleanBinaryKillsOnceInTwentySurvivesWhateverTheLuckOfTheFirstBallots(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		for _, pattern := range []string{"sssssssssssssssssssk", "kssssssssssssssssss", "sssksssssssssssssss"} {
			if got, _ := ballotStatus(t, pattern); got != report.Survived {
				t.Fatalf("pattern %s: got %s, want survived", pattern, got)
			}
		}
	})
}

func TestAMutantTheMainRunKilledButSixCleanBallotsSurvivedGetsTwentyBallotsBeforeASurvivorVerdict(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if got, _ := ballotStatus(t, "ssssssskkkkkkkkkkkkkkkkkk"); got != report.Nondeterministic {
			t.Fatalf("a kill the first six ballots missed is not survived: got %s", got)
		}
	})
}

func TestAMutantInAFunctionThatReadsTheClockNeedsTwentyUnanimousBallotsNotSix(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		pattern := "kkkkkkkkkkkkssssssssssssss"
		if got, _ := ballotStatusOf(t, pattern, "Add"); got != report.Killed {
			t.Fatalf("a function that never reads the clock is judged by six unanimous ballots: got %s", got)
		}
		if got, _ := ballotStatusOf(t, pattern, "Tick"); got != report.Nondeterministic {
			t.Fatalf("a function that reads the clock is judged by twenty ballots: got %s", got)
		}
	})
}

func TestTheBallotTallyDecidesByUnanimityBelowTenAndByRateAbove(t *testing.T) {
	cases := []struct {
		killed, survived int
		want             report.Status
	}{
		{6, 0, report.Killed},
		{0, 6, report.Survived},
		{4, 2, report.Nondeterministic},
		{8, 1, report.Nondeterministic},
		{11, 1, report.Killed},
		{55, 5, report.Killed},
		{6, 54, report.Survived},
		{20, 20, report.Nondeterministic},
		{28, 12, report.Nondeterministic},
		{12, 48, report.Survived},
		{13, 47, report.Nondeterministic},
		{54, 6, report.Nondeterministic},
	}
	for _, c := range cases {
		if got := (ballotTally{c.killed, c.survived}).verdict(""); got != c.want {
			t.Errorf("%d killed %d survived = %s, want %s", c.killed, c.survived, got, c.want)
		}
	}
}

func TestTheBallotLimitFollowsTheCostOfOneVote(t *testing.T) {
	if got := ballotLimit(10 * time.Millisecond); got != standaloneMaxBallots {
		t.Fatalf("a cheap vote gets the cap: %d", got)
	}
	if got := ballotLimit(time.Second); got >= standaloneBallot {
		t.Fatalf("a second per vote keeps the legacy rule: %d", got)
	}
}

func TestOnlyATallyNearTheKillThresholdAfterTheFullBallotIsAmbiguous(t *testing.T) {
	cases := []struct {
		killed, survived int
		want             bool
	}{
		{60, 0, false},
		{58, 2, true},
		{51, 9, true},
		{44, 16, false},
		{20, 40, false},
		{5, 5, false},
		{9, 51, true},
		{3, 57, false},
	}
	for _, c := range cases {
		if got := (ballotTally{c.killed, c.survived}).ambiguous(""); got != c.want {
			t.Errorf("%d killed %d survived: ambiguous = %v, want %v", c.killed, c.survived, got, c.want)
		}
	}
}

func TestAMutantTheMainRunKilledAndTheBallotsKillThreeTimesInFourStaysKilled(t *testing.T) {
	cases := []struct {
		killed, survived int
		prior            report.Status
		want             report.Status
		ambiguous        bool
	}{
		{53, 7, report.Killed, report.Killed, false},
		{45, 15, report.Killed, report.Killed, true},
		{44, 16, report.Killed, report.Nondeterministic, true},
		{53, 7, report.Survived, report.Nondeterministic, true},
		{53, 7, "", report.Nondeterministic, true},
	}
	for _, c := range cases {
		tally := ballotTally{c.killed, c.survived}
		if got := tally.verdict(c.prior); got != c.want {
			t.Errorf("%d killed %d survived prior %q = %s, want %s", c.killed, c.survived, c.prior, got, c.want)
		}
		if got := tally.ambiguous(c.prior); got != c.ambiguous {
			t.Errorf("%d killed %d survived prior %q: ambiguous = %v, want %v", c.killed, c.survived, c.prior, got, c.ambiguous)
		}
	}
}

func TestTheRefinementNeverAddsMoreThanTwentyVotesToTheFullBallot(t *testing.T) {
	for _, wall := range []time.Duration{time.Millisecond, 50 * time.Millisecond, time.Second} {
		if got := refineLimit(standaloneMaxBallots, wall) - standaloneMaxBallots; got > standaloneRefineExtra {
			t.Errorf("wall %s refines %d extra votes, cap %d", wall, got, standaloneRefineExtra)
		}
	}
}

func TestAMixedLegacyBallotIsDecidedByTheMainRunNotLeftNondeterministic(t *testing.T) {
	cases := []struct {
		killed, survived int
		prior, want      report.Status
	}{
		{1, 1, report.Killed, report.Killed},
		{1, 1, report.Survived, report.Survived},
		{1, 1, report.TimedOut, report.Nondeterministic},
		{1, 1, "", report.Nondeterministic},
		{2, 0, report.Survived, report.Killed},
		{0, 2, report.Killed, report.Survived},
		{1, 2, report.Killed, report.Nondeterministic},
	}
	for _, c := range cases {
		if got := (ballotTally{c.killed, c.survived}).legacy(c.prior); got != c.want {
			t.Errorf("%d killed %d survived prior %q = %s, want %s", c.killed, c.survived, c.prior, got, c.want)
		}
	}
}
