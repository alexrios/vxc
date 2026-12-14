package mutate

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func survivorsOf(t *testing.T, confirm bool) int {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/latekill", "./...")
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", ConfirmSurvivors: confirm}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var survived int
	for _, m := range res.Mutants {
		if m.Function == "Double" && strings.Contains(m.Original, "*") && m.Status == report.Survived {
			survived++
		}
	}
	return survived
}

func TestSurvivorKilledOnlyByATestCoverageDoesNotMapIsConfirmedKilled(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		if survivorsOf(t, false) == 0 {
			t.Fatal("fixture has no coverage-missed survivor without confirmation")
		}
		if n := survivorsOf(t, true); n != 0 {
			t.Fatalf("%d survivors after confirmation, want 0", n)
		}
	})
}

func TestSurvivorKilledOnceButNotTwiceIsNondeterministicAndNamesTheTest(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		root, pkgs := loadFixtureDir(t, "testdata/nondetkill", "./...")
		env := []string{"NONDETKILL_DIR=" + t.TempDir()}
		res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Env: env, ConfirmSurvivors: true}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		var named bool
		for _, m := range res.Mutants {
			if m.Function == "Double" && strings.Contains(m.Original, "*") && m.Status == report.Survived {
				t.Errorf("mutant %d survived although a whole-binary run killed it once", m.ID)
			}
			if m.Status == report.Nondeterministic && strings.Contains(strings.Join(m.NondeterministicBy, ","), "TestLate") {
				named = true
			}
		}
		if !named {
			t.Error("no mutant came out nondeterministic naming TestLate")
		}
	})
}

func TestATestReachesThePackageOnlyThroughExecutedBlocksOfItsOwnFiles(t *testing.T) {
	p := &pkgRun{pkg: golist.Package{ImportPath: "example.com/a"}}
	cases := []struct {
		name   string
		blocks []block
		want   bool
	}{
		{"own file executed", []block{{File: "example.com/a/x.go", Count: 2}}, true},
		{"own file never executed", []block{{File: "example.com/a/x.go", Count: 0}}, false},
		{"other package", []block{{File: "example.com/a/sub/y.go", Count: 3}, {File: "example.com/b/z.go", Count: 1}}, false},
		{"nothing", nil, false},
	}
	for _, c := range cases {
		if got := p.reachesPackage(c.blocks); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestASurvivorKilledTwiceButNotOnASerialRerunIsNondeterministicAtEveryJobs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/nondetkill2", "./...")
	for _, jobs := range []int{1, 4} {
		env := []string{"NONDETKILL_DIR=" + t.TempDir()}
		res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Env: env, ConfirmSurvivors: true}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		var named bool
		for _, m := range res.Mutants {
			if m.Function == "Double" && strings.Contains(m.Original, "*") && m.Status == report.Killed {
				t.Errorf("jobs %d: mutant %d killed by a test that fails only its first two runs", jobs, m.ID)
			}
			if m.Status == report.Nondeterministic && strings.Contains(strings.Join(m.NondeterministicBy, ","), "TestLate") {
				named = true
			}
		}
		if !named {
			t.Errorf("jobs %d: no mutant nondeterministic naming TestLate", jobs)
		}
	}
}

func TestSurvivorWhoseCandidateTestsNeverReachItIsNotRerun(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		root, pkgs := loadFixtureDir(t, "testdata/gateskip", "./...")
		res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", ConfirmSurvivors: true}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		var survived int
		for _, m := range res.Mutants {
			if m.Function == "Fn" && m.Status == report.Survived {
				survived++
			}
		}
		if survived < 2 {
			t.Fatalf("%d survivors in Fn, want at least 2", survived)
		}
		if res.Packages[0].SurvivorsRerun != 0 {
			t.Fatalf("%d survivors rerun, want 0: TestNegative never reaches them", res.Packages[0].SurvivorsRerun)
		}
	})
}

func TestGateKeepsAKillThatNeedsTheOrderOfTheCandidateTests(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a fixture module")
		}
		root, pkgs := loadFixtureDir(t, "testdata/gatelate", "./...")
		res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", ConfirmSurvivors: true}, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		var padSurvivors int
		for _, m := range res.Mutants {
			if m.Function == "Double" && strings.Contains(m.Original, "*") && m.Status == report.Survived {
				t.Errorf("mutant %d survived although TestWarmup then TestLate kills it", m.ID)
			}
			if m.Function == "Pad" && m.Status == report.Survived {
				padSurvivors++
			}
		}
		if padSurvivors < 2 {
			t.Fatalf("%d Pad survivors, want at least 2 so the gate engages", padSurvivors)
		}
	})
}
