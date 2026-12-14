package ci

import (
	"context"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, files)
	git(t, dir, "init", "-q")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func options(t *testing.T, dir string) Options {
	t.Helper()
	return Options{Dir: dir, Base: "HEAD", Patterns: []string{"./..."}, CacheDir: filepath.Join(t.TempDir(), "cache"), Retries: 1, NoFast: true, Now: time.Now}
}

var base = map[string]string{
	"go.mod":         "module example.com/fx\n\ngo 1.22\n",
	"a/a.go":         "package a\n\nfunc Add(x, y int) int { return x + y }\n",
	"a/a_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n",
	"b/b.go":         "package b\n\nimport \"example.com/fx/a\"\n\nfunc Twice(x int) int { return a.Add(x, x) }\n",
	"b/b_test.go":    "package b\n\nimport \"testing\"\n\nfunc TestTwice(t *testing.T) {\n\tif Twice(2) != 4 {\n\t\tt.Fatal(\"twice\")\n\t}\n}\n",
	"c/c.go":         "package c\n\nfunc One() int { return 1 }\n",
	"c/c_test.go":    "package c\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n",
	"README.md":      "docs\n",
	"c/testdata/x.t": "x\n",
}

func targets(p Plan) []string {
	var out []string
	for _, tg := range p.Targets {
		out = append(out, filepath.Base(tg.Package))
	}
	slices.Sort(out)
	return out
}

func TestPlanAffectedPackagesFollowDependents(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n"})
	plan, err := makePlan(t, options(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != ModePackages || !slices.Equal(targets(plan), []string{"a", "b"}) {
		t.Fatalf("plan = %s %v, want packages [a b]", plan.Mode, targets(plan))
	}
}

func TestPlanFileOutsidePackagesRunsSuiteAndTestdataStaysLocal(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"README.md": "more docs\n"})
	opts := options(t, dir)
	plan, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != ModeFull {
		t.Fatalf("a file outside every package must run the suite, got %s", plan.Mode)
	}
	write(t, dir, map[string]string{"c/testdata/x.t": "y\n", "README.md": "docs\n"})
	if plan, err = makePlan(t, opts); err != nil {
		t.Fatal(err)
	}
	if plan.Mode != ModePackages || !slices.Equal(targets(plan), []string{"c"}) {
		t.Fatalf("testdata change plan = %s %v, want packages [c]", plan.Mode, targets(plan))
	}
}

func TestPlanGoModRunsEverything(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"go.mod": "module example.com/fx\n\ngo 1.23\n"})
	plan, err := makePlan(t, options(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != ModeFull || len(plan.Targets) != 3 {
		t.Fatalf("plan = %s with %d targets, want full with 3", plan.Mode, len(plan.Targets))
	}
}

func TestExecuteBuildsOnceThenReusesBinaries(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n"})
	opts := options(t, dir)
	first, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Pass || first.Build.Built != 2 || first.Run.Tests != 2 {
		t.Fatalf("first run = pass %v built %d tests %d, want pass, 2 built, 2 tests", first.Pass, first.Build.Built, first.Run.Tests)
	}
	second, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if second.Build.Reused != 2 || second.Build.Built != 0 {
		t.Fatalf("second run reused %d built %d, want 2 reused", second.Build.Reused, second.Build.Built)
	}
}

func TestExecuteReportsFailureAndBuildError(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return x - y }\n"})
	res, err := Execute(t.Context(), options(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass || res.Run.Failed != 2 {
		t.Fatalf("pass %v failed %d, want a failing run with 2 failed tests", res.Pass, res.Run.Failed)
	}
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return x + }\n"})
	res, err = Execute(t.Context(), options(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass || res.Build.Failed == 0 {
		t.Fatalf("pass %v build failures %d, want a failing build", res.Pass, res.Build.Failed)
	}
}

func TestExecuteReportsFlakyTestWithoutHidingIt(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/fl\n\ngo 1.22\n",
		"f/f.go":      "package f\n",
		"f/f_test.go": "package f\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestOnce(t *testing.T) {\n\tif _, err := os.Stat(\"seen\"); err != nil {\n\t\tos.WriteFile(\"seen\", nil, 0o644)\n\t\tt.Fatal(\"first attempt\")\n\t}\n}\n",
	}
	dir := fixture(t, files)
	t.Cleanup(func() { os.Remove(filepath.Join(dir, "f", "seen")) })
	opts := options(t, dir)
	opts.Full = true
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pass || res.Run.Flaky != 1 {
		t.Fatalf("pass %v flaky %d, want a pass that reports 1 flaky test", res.Pass, res.Run.Flaky)
	}
}

func TestExecuteWithoutRetriesFailsFlakyTest(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/fl\n\ngo 1.22\n",
		"f/f.go":      "package f\n",
		"f/f_test.go": "package f\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) { t.Fatal(\"x\") }\n",
	}
	dir := fixture(t, files)
	opts := options(t, dir)
	opts.Full, opts.Retries = true, 0
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass || res.Run.Packages[0].Tests[0].Attempts != 1 {
		t.Fatalf("pass %v, want a failure after one attempt", res.Pass)
	}
}

func makePlan(t *testing.T, opts Options) (Plan, error) {
	t.Helper()
	lst, err := load(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return MakePlan(t.Context(), opts, lst)
}

func TestExecuteFailsPackageOnVetFindingLikeGoTest(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nimport \"fmt\"\n\nfunc Add(x, y int) int { fmt.Printf(\"%d\", \"x\"); return x + y }\n"})
	res, err := Execute(t.Context(), options(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass {
		t.Fatal("a printf vet failure must fail the pass, as it fails go test")
	}
	vetted := false
	for _, p := range res.Run.Packages {
		vetted = vetted || p.VetErr != ""
	}
	if !vetted {
		t.Fatalf("no package carries the vet report: %+v", res.Run.Packages)
	}
	opts := options(t, dir)
	opts.NoVet = true
	if res, err = Execute(t.Context(), opts); err != nil || !res.Pass {
		t.Fatalf("with vet off the pass must succeed: %v pass=%v", err, res != nil && res.Pass)
	}
}

func TestPlanRunsSuiteWhenBaseIsMissing(t *testing.T) {
	dir := fixture(t, base)
	opts := options(t, dir)
	opts.Base = "origin/nothing"
	plan, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != ModeFull || len(plan.Targets) != 3 {
		t.Fatalf("plan = %s with %d targets, want the full suite", plan.Mode, len(plan.Targets))
	}
}

type stubBackend struct{}

func (stubBackend) Plan(context.Context, Options) (Plan, []golist.Package, error) {
	return Plan{Mode: ModeSelected, Reason: "stub"}, nil, nil
}

func (stubBackend) Run(context.Context, Options, Plan) (BuildStats, RunStats, error) {
	return BuildStats{Reused: 1}, RunStats{Pass: true, Tests: 3}, nil
}

func TestExecuteUsesTheBackendOfTheOptions(t *testing.T) {
	opts := options(t, t.TempDir())
	opts.Backend = stubBackend{}
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pass || res.Plan.Reason != "stub" || res.Build.Reused != 1 || res.Run.Tests != 3 {
		t.Fatalf("result = %+v, want the stub backend's plan, build and run", res)
	}
}

func TestExecuteWithGoTestRunnerMatchesTheBinaryRunner(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return x - y }\n"})
	opts := options(t, dir)
	opts.GoTest = true
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass || res.Run.Failed != 2 || res.Run.Tests != 2 {
		t.Fatalf("gotest runner: pass %v failed %d tests %d, want a failure of 2 of 2", res.Pass, res.Run.Failed, res.Run.Tests)
	}
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n"})
	if res, err = Execute(t.Context(), opts); err != nil || !res.Pass || res.Run.Tests != 2 {
		t.Fatalf("gotest runner on passing code: %v pass=%v", err, res != nil && res.Pass)
	}
}

func TestGoTestRunnerReportsFlakyAndBuildFailure(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/fl\n\ngo 1.22\n",
		"f/f.go":      "package f\n",
		"f/f_test.go": "package f\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestOnce(t *testing.T) {\n\tif _, err := os.Stat(\"seen\"); err != nil {\n\t\tos.WriteFile(\"seen\", nil, 0o644)\n\t\tt.Fatal(\"first attempt\")\n\t}\n}\n",
	}
	dir := fixture(t, files)
	t.Cleanup(func() { os.Remove(filepath.Join(dir, "f", "seen")) })
	opts := options(t, dir)
	opts.Full, opts.GoTest = true, true
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pass || res.Run.Flaky != 1 {
		t.Fatalf("pass %v flaky %d, want a pass with 1 flaky test", res.Pass, res.Run.Flaky)
	}
	write(t, dir, map[string]string{"f/f.go": "package f\n\nfunc Broken( {\n"})
	if res, err = Execute(t.Context(), opts); err != nil || res.Pass {
		t.Fatalf("a package that does not compile must fail: %v", err)
	}
}

func TestVetUsesTheLinterFindingsPerPackage(t *testing.T) {
	dir := fixture(t, base)
	script := filepath.Join(t.TempDir(), "vxlint")
	body := "#!/bin/sh\necho '[{\"file\":\"a/a.go\",\"line\":5,\"col\":1,\"rule\":\"govet\",\"message\":\"printf: bad verb\"}]'\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := options(t, dir)
	opts.Linter = script
	failed := Vet(t.Context(), opts, []string{"example.com/fx/a"}, map[string]string{"example.com/fx/a": filepath.Join(dir, "a")})
	if got := failed["example.com/fx/a"]; got != "a/a.go:5: printf: bad verb" {
		t.Fatalf("vet report = %q", got)
	}
}

func TestVetFallsBackToGoVetWhenTheLinterFails(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nimport \"fmt\"\n\nfunc Add(x, y int) int { fmt.Printf(\"%d\", \"x\"); return x + y }\n"})
	var log strings.Builder
	opts := options(t, dir)
	opts.Linter = filepath.Join(t.TempDir(), "missing")
	opts.Log = &log
	failed := Vet(t.Context(), opts, []string{"example.com/fx/a"}, nil)
	if len(failed) == 0 || !strings.Contains(log.String(), "using go vet") {
		t.Fatalf("failed=%v log=%q, want a go vet report and the fallback message", failed, log.String())
	}
}

func TestFastPathRunsGoTestStraightAwayWithNoHistory(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n"})
	opts := options(t, dir)
	opts.NoFast = false
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Plan.Fast || res.Plan.Mode != ModeFull || !res.Pass || res.Run.Tests != 3 || res.Build.Built != 0 {
		t.Fatalf("first run: fast=%v mode=%s pass=%v tests=%d built=%d, want a fast whole-suite pass of 3 tests", res.Plan.Fast, res.Plan.Mode, res.Pass, res.Run.Tests, res.Build.Built)
	}
	if got := res.Plan.Files; len(got) != 1 || got[0] != "a/a.go" {
		t.Fatalf("changed files = %v, want a/a.go from git diff", got)
	}
	if loadFast(opts.CacheDir).FullMS == 0 {
		t.Fatal("the fast run must record the wall of the whole suite")
	}
}

func TestFastDecisionComparesSavingWithPipelineCost(t *testing.T) {
	cases := []struct {
		name string
		st   fastState
		fast bool
	}{
		{"no pipeline history, small suite", fastState{FullMS: 800}, true},
		{"no pipeline history, big suite learns", fastState{FullMS: learnAboveMS + 1}, false},
		{"saving below twice the cost", fastState{FullMS: 1000, PlanMS: 300, OverheadMS: 300, Skipped: 0.9}, true},
		{"saving above twice the cost", fastState{FullMS: 10000, PlanMS: 300, OverheadMS: 300, Skipped: 0.9}, false},
		{"nothing skipped", fastState{FullMS: 10000, PlanMS: 1, OverheadMS: 1, Skipped: 0}, true},
	}
	for _, c := range cases {
		opts := Options{Base: "HEAD", CacheDir: t.TempDir()}
		storeFast(opts.CacheDir, c.st)
		if _, fast := fastReason(opts); fast != c.fast {
			t.Errorf("%s: fast = %v, want %v", c.name, fast, c.fast)
		}
	}
	empty := Options{Base: "HEAD", CacheDir: t.TempDir()}
	if _, fast := fastReason(empty); !fast {
		t.Error("no history at all must take the fast path")
	}
}

func TestFastPathFailsOnATestFailure(t *testing.T) {
	dir := fixture(t, base)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return x - y }\n"})
	opts := options(t, dir)
	opts.NoFast = false
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pass || res.Run.Failed == 0 || !res.Plan.Fast {
		t.Fatalf("pass=%v failed=%d fast=%v, want a failing fast run", res.Pass, res.Run.Failed, res.Plan.Fast)
	}
	if loadFast(opts.CacheDir).FullMS != 0 {
		t.Fatal("a failing run must not record the suite wall")
	}
}

func TestUnattributedPackageFailureIsRetriedOnce(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/ua\n\ngo 1.22\n",
		"u/u.go":      "package u\n",
		"u/u_test.go": "package u\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tif _, err := os.Stat(\"seen\"); err != nil {\n\t\tos.WriteFile(\"seen\", nil, 0o644)\n\t\tos.Exit(3)\n\t}\n\tos.Exit(m.Run())\n}\n\nfunc TestOK(t *testing.T) {}\n",
	}
	dir := fixture(t, files)
	t.Cleanup(func() { os.Remove(filepath.Join(dir, "u", "seen")) })
	opts := options(t, dir)
	opts.Full = true
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pass {
		t.Fatalf("a package that fails once with no failing test and then passes must pass: %+v", res.Run.Packages)
	}
	if res.Run.Flaky != 1 || res.Run.Packages[0].Flaky != "exit" {
		t.Fatalf("the retried package must be reported flaky with its cause: flaky=%d %+v", res.Run.Flaky, res.Run.Packages)
	}
	found := false
	for _, f := range res.Findings(res.Packages) {
		found = found || f.Name == "flaky-package" && strings.Contains(f.Message, "exit")
	}
	if !found {
		t.Fatal("no flaky-package finding for the retried package")
	}
	opts.Retries = 0
	os.Remove(filepath.Join(dir, "u", "seen"))
	if res, err = Execute(t.Context(), opts); err != nil || res.Pass {
		t.Fatalf("with no retries the unattributed failure must fail the pass: %v", err)
	}
}
