package replay

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

const fixPkg = "example.com/fix"

const (
	goMod = "module example.com/fix\n\ngo 1.22\n"

	sumInit = `package fix

func Sum(a, b int) int {
	return a - b
}
`

	sumRefactor = `package fix

func Sum(a, b int) int {
	sum := a - b
	return sum
}
`

	sumFixed = `package fix

func Sum(a, b int) int {
	sum := a + b
	return sum
}
`

	sumGuard = `package fix

func Sum(a, b int) int {
	if a == 0 && b == 0 {
		return 0
	}
	sum := a + b
	return sum
}
`

	testZero = `package fix

import "testing"

func TestZero(t *testing.T) {
	if Sum(0, 0) != 0 {
		t.Fatal("Sum(0, 0) != 0")
	}
}
`

	testZeroAndSum = testZero + `
func TestSum(t *testing.T) {
	if Sum(2, 3) != 5 {
		t.Fatal("Sum(2, 3) != 5")
	}
}
`

	testAll = testZeroAndSum + `
func TestZeroGuard(t *testing.T) {
	if Sum(0, 0) != 0 {
		t.Fatal("guard")
	}
}
`

	sumMinus = `package fix

func Sum(a, b int) int {
	return a - b
}
`

	sumPlus = `package fix

func Sum(a, b int) int {
	return a + b
}
`

	testTwin = `package fix

import "testing"

func TestTwin(t *testing.T) {
	if Sum(3, 0) != 3 {
		t.Fatal("Sum(3, 0) != 3")
	}
}
`

	testTwinAndSlow = `package fix

import (
	"testing"
	"time"
)

func TestTwin(t *testing.T) {
	if Sum(3, 0) != 3 {
		t.Fatal("Sum(3, 0) != 3")
	}
}

func TestSlowSum(t *testing.T) {
	time.Sleep(20 * time.Millisecond)
	if Sum(2, 3) != 5 {
		t.Fatal("Sum(2, 3) != 5")
	}
}
`
)

type fixture struct {
	dir string
	fix string
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "user.name=fixture", "-c", "user.email=fixture@example.com"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitFiles(t *testing.T, dir, msg string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", msg)
	return gitRun(t, dir, "rev-parse", "HEAD")
}

func newRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	return dir
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := newRepo(t)
	commitFiles(t, dir, "init: add Sum", map[string]string{"go.mod": goMod, "sum.go": sumInit, "sum_test.go": testZero})
	commitFiles(t, dir, "refactor: tidy the summing variable", map[string]string{"sum.go": sumRefactor})
	fix := commitFiles(t, dir, "fix: Sum subtracted instead of adding", map[string]string{"sum.go": sumFixed, "sum_test.go": testZeroAndSum})
	commitFiles(t, dir, "fix: guard the zero case", map[string]string{"sum.go": sumGuard, "sum_test.go": testAll})
	return fixture{dir: dir, fix: fix}
}

func newPruneFixture(t *testing.T) fixture {
	t.Helper()
	dir := newRepo(t)
	commitFiles(t, dir, "init: add Sum", map[string]string{"go.mod": goMod, "sum.go": sumMinus, "sum_test.go": testTwin})
	fix := commitFiles(t, dir, "fix: Sum added instead of subtracting", map[string]string{"sum.go": sumPlus, "sum_test.go": testTwinAndSlow})
	return fixture{dir: dir, fix: fix}
}

func worktreeCount(t *testing.T, dir string) int {
	t.Helper()
	return strings.Count(gitRun(t, dir, "worktree", "list", "--porcelain"), "worktree ")
}

func wantBool(t *testing.T, name string, got *bool, want bool) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func TestRunChecksEachFixAtItsCommit(t *testing.T) {
	fx := newFixture(t)
	res, err := Run(context.Background(), Options{Repo: fx.dir, Commits: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.Examined != 2 {
		t.Fatalf("examined %d fixes, want 2", res.Examined)
	}
	if len(res.Bugs) != 1 || res.Bugs[0].Commit != fx.fix {
		t.Fatalf("bugs = %+v, want one bug at %s", res.Bugs, fx.fix)
	}
	bug := res.Bugs[0]
	if want := []string{fixPkg + ".TestSum"}; !slices.Equal(bug.Witnesses, want) {
		t.Fatalf("witnesses = %v, want %v", bug.Witnesses, want)
	}
	if len(bug.OldWitnesses) != 0 {
		t.Fatalf("old witnesses = %v, want none", bug.OldWitnesses)
	}
	wantBool(t, "prune_safe", bug.PruneSafe, true)
	wantBool(t, "select_safe", bug.SelectSafe, true)
	if len(bug.SelectMissed) != 0 {
		t.Fatalf("select missed %v, want none", bug.SelectMissed)
	}
	wantBool(t, "flagged", bug.Flagged, true)
	if want := []string{"sum.go:Sum"}; !slices.Equal(bug.FlaggedFunctions, want) {
		t.Fatalf("flagged functions = %v, want %v", bug.FlaggedFunctions, want)
	}
	if len(res.Discarded) != 1 || !strings.HasPrefix(res.Discarded[0].Reason, "no witness") {
		t.Fatalf("discarded = %+v, want the guard fix as no witness", res.Discarded)
	}
	if res.Totals.PruneChecked != 1 || res.Totals.PruneSafe != 1 || res.Totals.FlagChecked != 1 || res.Totals.Flagged != 1 {
		t.Fatalf("totals = %+v", res.Totals)
	}
	if n := worktreeCount(t, fx.dir); n != 1 {
		t.Fatalf("worktrees = %d, want only the main one", n)
	}
}

func TestRunPinsFixWitnessAgainstPruneFalsePositive(t *testing.T) {
	fx := newPruneFixture(t)
	res, err := Run(context.Background(), Options{Repo: fx.dir, Commits: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bugs) != 1 {
		t.Fatalf("bugs = %+v, want one", res.Bugs)
	}
	bug := res.Bugs[0]
	wantBool(t, "prune_safe", bug.PruneSafe, true)
	wantBool(t, "prune_safe_unpinned", bug.PruneSafeUnpinned, false)
	if !bug.PinnedWitness {
		t.Fatalf("pinned_witness = false, want the fix's own test pinned")
	}
	if res.Totals.PinnedWitnessBugs != 1 || res.Totals.PruneSafeUnpinned != 0 || res.Totals.PruneUnpinnedChecked != 1 {
		t.Fatalf("totals = %+v", res.Totals)
	}
}

func TestRunDetectsPruneFalsePositive(t *testing.T) {
	fx := newPruneFixture(t)
	res, err := Run(context.Background(), Options{Repo: fx.dir, Commits: 5, PinHistory: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bugs) != 1 {
		t.Fatalf("bugs = %+v, want one", res.Bugs)
	}
	bug := res.Bugs[0]
	if want := []string{fixPkg + ".TestSlowSum"}; !slices.Equal(bug.Witnesses, want) {
		t.Fatalf("witnesses = %v, want %v", bug.Witnesses, want)
	}
	wantBool(t, "prune_safe", bug.PruneSafe, false)
	if want := []string{fixPkg + ".TestSlowSum"}; !slices.Equal(bug.RemovedFailing, want) {
		t.Fatalf("removed failing = %v, want %v", bug.RemovedFailing, want)
	}
	if len(bug.KeptFailing) != 0 {
		t.Fatalf("kept failing = %v, want none", bug.KeptFailing)
	}
	wantBool(t, "select_safe", bug.SelectSafe, true)
}

func TestRunTimesOutAFixAndKeepsRepositoryClean(t *testing.T) {
	fx := newFixture(t)
	res, err := Run(context.Background(), Options{Repo: fx.dir, Commits: 5, BugTimeout: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bugs) != 0 {
		t.Fatalf("bugs = %+v, want none", res.Bugs)
	}
	if len(res.Discarded) != 2 || res.Discarded[1].Commit != fx.fix || !strings.HasPrefix(res.Discarded[1].Reason, "timeout") {
		t.Fatalf("discarded = %+v, want the fix as timeout", res.Discarded)
	}
	if n := worktreeCount(t, fx.dir); n != 1 {
		t.Fatalf("worktrees = %d, want only the main one", n)
	}
}

func TestRunRejectsBadOptions(t *testing.T) {
	cases := map[string]Options{
		"zero commits":     {Repo: t.TempDir(), Commits: 0},
		"negative max":     {Repo: t.TempDir(), Commits: 1, MaxBugs: -1},
		"negative jobs":    {Repo: t.TempDir(), Commits: 1, Jobs: -1},
		"negative timeout": {Repo: t.TempDir(), Commits: 1, BugTimeout: -time.Second},
	}
	for name, opts := range cases {
		if _, err := Run(context.Background(), opts); err == nil {
			t.Fatalf("%s: want error", name)
		}
	}
}

func TestCheckPruneRecordsWhyTheProofFailed(t *testing.T) {
	bug := &Bug{}
	prune := &report.Prune{UnprovenReasons: []string{"p: the full suite fails before any test is removed (failing: TestX)", "p: 2 of 9 mutants survive"}}
	checkPrune(bug, nil, prune)
	if !bug.PruneUnproven || bug.PruneSafe != nil || !strings.Contains(bug.UnprovenReason, "failing: TestX); p: 2 of 9") {
		t.Fatalf("bug = %+v", bug)
	}
	bug = &Bug{}
	checkPrune(bug, nil, &report.Prune{})
	if bug.UnprovenReason != "no reason recorded" {
		t.Fatalf("reason = %q", bug.UnprovenReason)
	}
}

func TestCheckPruneNamesThePinThatKeepsAWitness(t *testing.T) {
	w := key{"p", "TestWitness"}
	prune := &report.Prune{Proven: true, Pinned: []report.PinnedTest{
		{Package: "p", Name: "TestWitness", Commit: strings.Repeat("a", 40), Subject: "fix: off by one"},
		{Package: "p", Name: "TestOther", Commit: strings.Repeat("b", 40), Subject: "fix: other"},
	}}
	bug := &Bug{}
	checkPrune(bug, []key{w}, prune)
	if len(bug.PinnedBy) != 1 || bug.PinnedBy[0] != "p.TestWitness: aaaaaaaaaaaa fix: off by one" {
		t.Fatalf("pinned by = %v", bug.PinnedBy)
	}
}
