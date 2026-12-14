package mutate

import (
	"context"
	"github.com/versatile-sh/vxc/audit/report"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func TestFailedTopLevelStripsSubtests(t *testing.T) {
	out := []byte("--- FAIL: TestA/sub (0.00s)\n--- FAIL: TestA (0.00s)\n--- FAIL: TestB (0.01s)\n")
	if got := failedTopLevel(out); !reflect.DeepEqual(got, []string{"TestA", "TestA", "TestB"}) {
		t.Fatalf("got %v", got)
	}
}

func TestEnvironmentFailureSignatures(t *testing.T) {
	for _, s := range []string{"listen tcp :80: bind: address already in use", "open x: no such file or directory", "dial: connection refused"} {
		if !environmentFailure.MatchString(s) {
			t.Errorf("%q not recognised", s)
		}
	}
	if environmentFailure.MatchString("--- FAIL: TestX\n    x_test.go:3: got 1 want 2") {
		t.Error("assertion failure taken for an environment failure")
	}
}

func TestScheduleRunsUnsafeAlonePastTheParallelPhaseAndConfirmsTwice(t *testing.T) {
	p := &pkgRun{opts: Options{Jobs: 4}}
	var mu sync.Mutex
	var active, maxActive int
	order := map[int][]int{}
	calls := 0
	p.schedule(6, func(i int) bool { return i >= 4 }, func(i int) bool {
		mu.Lock()
		calls++
		active++
		maxActive = max(maxActive, active)
		order[i] = append(order[i], active)
		mu.Unlock()
		defer func() { mu.Lock(); active--; mu.Unlock() }()
		return i == 1
	})
	if calls != 7 {
		t.Fatalf("calls = %d, want 6 plus the confirmation of one", calls)
	}
	for _, i := range []int{4, 5} {
		if !reflect.DeepEqual(order[i], []int{1}) {
			t.Errorf("unsafe %d ran with %v active", i, order[i])
		}
	}
	if last := order[1]; len(last) != 2 || last[1] != 1 {
		t.Errorf("confirmation of 1 ran with %v active", last)
	}
}

func portVerdicts(t *testing.T, jobs int) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/ports")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
	}
	return out
}

func TestParallelRunKeepsTheSerialVerdictsOnAFixedPort(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	serial, parallel := portVerdicts(t, 1), portVerdicts(t, 4)
	if len(serial) == 0 || !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v\nparallel %v", serial, parallel)
	}
}

func TestFlightMarksOnlyOverlappingCommands(t *testing.T) {
	alone := runCommand(t.Context(), "", nil, 0, "sleep", "0")
	if alone.Err != nil || alone.Contended {
		t.Fatalf("lone command: %+v", alone)
	}
	var wg sync.WaitGroup
	results := make([]cmdResult, 2)
	for k := range results {
		wg.Go(func() { results[k] = runCommand(t.Context(), "", nil, 0, "sleep", "0.3") })
	}
	wg.Wait()
	for k, r := range results {
		if r.Err != nil || !r.Contended {
			t.Fatalf("overlapping command %d: %+v", k, r)
		}
	}
	after := runCommand(t.Context(), "", nil, 0, "sleep", "0")
	if after.Contended {
		t.Fatalf("command after the overlap: %+v", after)
	}
}

func contendVerdicts(t *testing.T, jobs int) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/contend")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", MinTimeout: 300 * time.Millisecond, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
	}
	return out
}

func TestContendedKillsAndTimeoutsAreRevotedAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	serial, parallel := contendVerdicts(t, 1), contendVerdicts(t, 4)
	if len(serial) == 0 || !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v\nparallel %v", serial, parallel)
	}
	survivors := 0
	for _, s := range serial {
		if s == "survived" {
			survivors++
		}
	}
	if survivors == 0 {
		t.Fatalf("fixture has no survivor to be falsely killed: %v", serial)
	}
}

func TestStarvedNeedsLongWallAndLittleCPU(t *testing.T) {
	for _, c := range []struct {
		wall, cpu time.Duration
		want      bool
	}{
		{time.Second, 100 * time.Millisecond, true},
		{time.Second, 400 * time.Millisecond, false},
		{50 * time.Millisecond, time.Millisecond, false},
		{time.Second, 0, false},
	} {
		if got := (cmdResult{Wall: c.wall, CPU: c.cpu}).starved(); got != c.want {
			t.Errorf("wall %v cpu %v: %v, want %v", c.wall, c.cpu, got, c.want)
		}
	}
}

func starveRun(t *testing.T, hog bool) *report.Mutation {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/starve")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	guard := t.TempDir()
	if hog {
		var once sync.Once
		spawnHook = func(_ string, args []string) {
			if !slices.Contains(args, "-test.failfast") {
				return
			}
			once.Do(func() {
				var cmds []*exec.Cmd
				for range 40 * runtime.NumCPU() {
					c := exec.Command("sh", "-c", "while :; do :; done")
					if c.Start() == nil {
						cmds = append(cmds, c)
					}
				}
				go func() {
					for {
						if _, err := os.Stat(filepath.Join(guard, "slow")); err == nil {
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					for _, c := range cmds {
						_ = c.Process.Kill()
						_ = c.Wait()
					}
				}()
				time.Sleep(200 * time.Millisecond)
			})
		}
		t.Cleanup(func() { spawnHook = nil })
	}
	opts := Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", MinTimeout: 20 * time.Second, Env: []string{"VXA_GUARD_DIR=" + guard}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func verdictMap(res *report.Mutation) map[string]string {
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
	}
	return out
}

func TestKillUnderAnExternalCPUHogIsRevotedAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	hogged := starveRun(t, true)
	got := verdictMap(hogged)
	if len(got) == 0 {
		t.Fatal("no mutants")
	}
	for key, status := range got {
		if status != "survived" {
			t.Fatalf("%s is %s, want survived: the fixture checks nothing", key, status)
		}
	}
	revotes := 0
	for _, p := range hogged.Packages {
		revotes += p.Revotes
	}
	if revotes == 0 {
		t.Fatal("no re-vote was counted")
	}
}

func TestStagesAreAPureFunctionOfTheCoveringList(t *testing.T) {
	p := &pkgRun{pkg: golist.Package{ImportPath: "p"}}
	a, b, c := testID{Pkg: "p", Name: "A"}, testID{Pkg: "p", Name: "B"}, testID{Pkg: "p", Name: "C"}
	var want []stage
	for _, times := range []map[testID]time.Duration{
		{a: time.Second, b: 2 * time.Second, c: time.Millisecond},
		{a: time.Millisecond, b: time.Millisecond, c: 9 * time.Second},
		nil,
	} {
		m := &modRun{opts: Options{Selection: "cover"}, walls: times, procs: times, byPath: map[string]*pkgRun{"p": p}}
		got := m.stages([]testID{a, b, c})
		if want == nil {
			want = got
		}
		if !reflect.DeepEqual(got, want) || len(got) != 2 || !reflect.DeepEqual(got[0].names, []string{"A"}) || !reflect.DeepEqual(got[1].names, []string{"B", "C"}) {
			t.Fatalf("times %v: stages %+v", times, got)
		}
	}
}

func autoJobs(t *testing.T, fixture string) int {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 1 {
		t.Fatalf("packages %+v", res.Packages)
	}
	return res.Packages[0].Jobs
}

func TestAutoJobsFitTheTestsOwnParallelism(t *testing.T) {
	if testing.Short() || runtime.NumCPU() < 4 {
		t.Skip("needs four CPUs and builds fixture modules")
	}
	t.Setenv("GOMAXPROCS", "4")
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	defer func(old func() int) { cpuCount = old }(cpuCount)
	cpuCount = func() int { return 8 }
	light := autoJobs(t, "parlight")
	var heavy int
	for range 3 {
		if heavy = autoJobs(t, "parheavy"); heavy < light {
			return
		}
	}
	t.Fatalf("parallel heavy test got -j %d, single-thread test -j %d", heavy, light)
}

func TestTuneJobsFitsJobsTimesParallelismInTheCPUs(t *testing.T) {
	defer func(old func() int) { cpuCount = old }(cpuCount)
	cpuCount = func() int { return 8 }
	for _, c := range []struct {
		auto        bool
		jobs        int
		parallelism float64
		want        int
	}{
		{true, 4, 0, 4},
		{true, 4, 1.3, 4},
		{true, 4, 3, 2},
		{true, 4, 7.9, 1},
		{true, 4, 16, 1},
		{false, 4, 16, 4},
		{false, 1, 0, 1},
	} {
		p := &pkgRun{opts: Options{Jobs: c.jobs, JobsAuto: c.auto}, parallelism: c.parallelism}
		p.tuneJobs()
		if p.opts.Jobs != c.want || p.result.Jobs != c.want {
			t.Errorf("%+v: jobs %d, want %d", c, p.opts.Jobs, c.want)
		}
	}
}

func TestSurvivorKilledOnRecheckIsNondeterministicAndNamesTheFlippingTest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/coin")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Recheck: RecheckAll, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Mutants) == 0 {
		t.Fatal("no mutants")
	}
	for _, m := range res.Mutants {
		if m.Status != report.Nondeterministic || len(m.NondeterministicBy) != 1 || m.NondeterministicBy[0] != "TestSometimes" {
			t.Errorf("%s: %s by %v, want nondeterministic by TestSometimes", m.Key, m.Status, m.NondeterministicBy)
		}
	}
}

func flakeCoverVerdicts(t *testing.T, jobs int) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/flakecover")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key+" "+m.Function] = string(m.Status)
	}
	return out
}

func TestACoverageFailureKeepsItsLinesCoveredAtAnyJobs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	serial, parallel := flakeCoverVerdicts(t, 1), flakeCoverVerdicts(t, 8)
	if !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v\nparallel %v", serial, parallel)
	}
	seen := 0
	for key, status := range serial {
		if strings.HasSuffix(key, " Add") {
			seen++
			if status != "nondeterministic" {
				t.Errorf("%s is %s, want nondeterministic: its only test fails at baseline", key, status)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no mutant of Add")
	}
}

func quickVerdicts(t *testing.T, jobs int) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/quick")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, MinTimeout: 5 * time.Second, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
		if m.Status == report.Nondeterministic && !slices.Equal(m.NondeterministicBy, []string{"TestQuick"}) {
			t.Errorf("%s: nondeterministic by %v, want TestQuick", m.Key, m.NondeterministicBy)
		}
	}
	return out
}

func TestSurvivorRecheckRunsAloneSoAContentionSurvivorIsNotReportedSurvived(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	for key, status := range quickVerdicts(t, 1) {
		if status != "killed" {
			t.Errorf("-j 1: %s is %s, want killed", key, status)
		}
	}
	for key, status := range quickVerdicts(t, 4) {
		if status != "killed" && status != "nondeterministic" {
			t.Errorf("-j 4: %s is %s, want killed or nondeterministic", key, status)
		}
	}
}

func TestMapOrderSpansFlagsFunctionsThatIterateAMap(t *testing.T) {
	dir := t.TempDir()
	src := `package p

import "maps"

type box struct{ items map[string]int }

func typeAsserted(temp any) {
	if m, ok := temp.(map[string]any); ok {
		for k := range m {
			_ = k
		}
	}
}

func viaMapsValues(m map[string]int) []int {
	var out []int
	for v := range maps.Values(m) {
		out = append(out, v)
	}
	return out
}

func viaField(b *box) {
	for k := range b.items {
		_ = k
	}
}

func madeLocally() {
	m := make(map[int]int)
	for k := range m {
		_ = k
	}
}

func overSlice(xs []int) {
	for _, x := range xs {
		_ = x
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	spans := mapOrderSpans(dir, []string{"p.go"})["p.go"]
	lines := strings.Split(src, "\n")
	flagged := map[string]bool{}
	for _, sp := range spans {
		name := strings.Fields(strings.TrimPrefix(lines[sp.from-1], "func "))[0]
		flagged[strings.SplitN(name, "(", 2)[0]] = true
	}
	for _, want := range []string{"typeAsserted", "viaMapsValues", "viaField", "madeLocally"} {
		if !flagged[want] {
			t.Errorf("%s not flagged: %v", want, flagged)
		}
	}
	if flagged["overSlice"] {
		t.Errorf("overSlice flagged")
	}
}

func TestMutantsInAMapIteratingFunctionAreSettledByUnanimousSoloVotes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/mapflip")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
	res, err := Run(t.Context(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	total, add := 0, 0
	for _, m := range res.Mutants {
		switch m.Function {
		case "Total":
			total++
			if m.Status != report.Nondeterministic {
				t.Errorf("%s: %s, want nondeterministic", m.Key, m.Status)
			}
		case "Add":
			add++
			if m.Status != report.Survived {
				t.Errorf("%s: %s, want survived: no map iteration there", m.Key, m.Status)
			}
		}
	}
	if total == 0 || add == 0 {
		t.Fatalf("mutants: Total %d, Add %d", total, add)
	}
}

func TestClockReadingTestsAreSuspectOnlyWhenRunInParallel(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"p.go":      "package p\n\nimport \"time\"\n\nvar now = time.Now\n\nfunc Stamp() int64 { return now().UnixNano() }\n\nfunc Plain() int { return 1 }\n",
		"p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestStamp(t *testing.T) { _ = Stamp() }\n\nfunc TestPlain(t *testing.T) { _ = Plain() }\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, jobs := range []int{1, 4} {
		p := &pkgRun{opts: Options{Jobs: jobs}, pkg: golist.Package{ImportPath: "p", Dir: dir, GoFiles: []string{"p.go"}, TestGoFiles: []string{"p_test.go"}}}
		m := &modRun{pkgs: []*pkgRun{p}, byPath: map[string]*pkgRun{"p": p}}
		p.mod = m
		stamp, plain := testID{Pkg: "p", Name: "TestStamp"}, testID{Pkg: "p", Name: "TestPlain"}
		if m.riskyTest(stamp) {
			t.Errorf("jobs %d: reading the clock must not make a test risky", jobs)
		}
		if m.suspectTest(stamp) {
			t.Errorf("jobs %d: a clock read must not make a kill suspect", jobs)
		}
		if !m.clockSuspect(stamp) {
			t.Errorf("jobs %d: TestStamp must be clock suspect at every -j", jobs)
		}
		if m.clockSuspect(plain) {
			t.Errorf("jobs %d: TestPlain suspect", jobs)
		}
	}
}

func blindVerdicts(t *testing.T, jobs int) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/blind")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key+" "+m.Function] = string(m.Status)
	}
	return out
}

func TestUncoveredMutantsAreNondeterministicWhileATestLeavesNoProfile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	serial, parallel := blindVerdicts(t, 1), blindVerdicts(t, 8)
	if !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v\nparallel %v", serial, parallel)
	}
	hidden := 0
	for key, status := range serial {
		if strings.HasSuffix(key, " Hidden") {
			hidden++
			if status != "nondeterministic" {
				t.Errorf("%s is %s, want nondeterministic: a test that left no profile may cover it", key, status)
			}
		}
	}
	if hidden == 0 {
		t.Fatal("no mutant of Hidden")
	}
}

func TestABlindTestThatPassesOnTheOriginalKillsWhatItCatches(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/blindkill")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	killed := 0
	for _, m := range res.Mutants {
		if m.Function != "Hidden" {
			continue
		}
		if m.Status == report.Killed {
			killed++
		}
		if m.Status == report.NotCovered || m.Status == report.Nondeterministic {
			t.Errorf("%s is %s, want killed or survived", m.Key, m.Status)
		}
	}
	if killed == 0 {
		t.Fatal("the blind test killed nothing")
	}
}

func coBaseVerdicts(t *testing.T, jobs int) (map[string]string, int) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/cobase")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
	}
	flaky := 0
	for _, p := range res.Packages {
		flaky += p.Flaky
	}
	return out, flaky
}

func TestBaselineClassificationFromAContendedRunMatchesTheSoloOne(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	serial, serialFlaky := coBaseVerdicts(t, 1)
	parallel, parallelFlaky := coBaseVerdicts(t, 8)
	if serialFlaky != 0 || parallelFlaky != 0 {
		t.Errorf("flaky tests: serial %d, parallel %d, want none", serialFlaky, parallelFlaky)
	}
	if !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v\nparallel %v", serial, parallel)
	}
	if len(serial) == 0 {
		t.Fatal("no mutants")
	}
}

func TestSurvivorKilledByAClockTestOnRecheckIsNondeterministicAtAnyJobs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/coinclock")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	for _, jobs := range []int{1, 4} {
		opts := Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
		res, err := Run(t.Context(), opts, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Mutants) == 0 {
			t.Fatal("no mutants")
		}
		for _, m := range res.Mutants {
			if m.Status != report.Nondeterministic {
				t.Errorf("jobs %d: %s is %s, want nondeterministic", jobs, m.Key, m.Status)
			}
		}
	}
}

func TestAClockTestKillIsRecheckedAtEveryJobs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/clockkill")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	for _, jobs := range []int{1, 4} {
		opts := Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
		res, err := Run(t.Context(), opts, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Mutants) == 0 {
			t.Fatal("no mutants")
		}
		for _, m := range res.Mutants {
			if m.Status == report.Killed {
				t.Errorf("jobs %d: %s is %s, want not killed", jobs, m.Key, m.Status)
			}
		}
	}
}

func TestAFastRandomTestIsCoverRunUntilItsLinesAgree(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/randcover")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	rare := 0
	for _, m := range res.Mutants {
		if m.Function == "Rare" {
			rare++
			if m.Status == report.NotCovered {
				t.Errorf("%s is not_covered, want covered: only a late cover run reaches it", m.Key)
			}
		}
	}
	if rare == 0 {
		t.Fatal("no mutant of Rare")
	}
}

func TestClockSurvivorKilledOnlyOnItsThirdRecheckIsNondeterministic(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/coinlate")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	for _, jobs := range []int{1} {
		opts := Options{Root: root, Jobs: jobs, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, Env: []string{"VXA_GUARD_DIR=" + t.TempDir()}}
		res, err := Run(t.Context(), opts, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Mutants) == 0 {
			t.Fatal("no mutants")
		}
		for _, m := range res.Mutants {
			if m.Status != report.Nondeterministic {
				t.Errorf("jobs %d: %s is %s, want nondeterministic", jobs, m.Key, m.Status)
			}
		}
	}
}

func TestAHangingVolatileTestNeverShadowsASteadyKill(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/hangfirst")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", MinTimeout: 5 * time.Second}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, m := range res.Mutants {
		seen++
		if m.Status != report.Killed || len(m.KilledBy) != 1 || m.KilledBy[0] != "TestSteadyFailsOnAnyChange" {
			t.Errorf("%s: %s by %v, want killed by TestSteadyFailsOnAnyChange", m.Key, m.Status, m.KilledBy)
		}
	}
	if seen == 0 {
		t.Fatal("no mutants")
	}
}

func TestASlowClockSurvivorIsRecheckedOnceNotThrice(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/slowclock")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	guard := t.TempDir()
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all", Recheck: RecheckTargeted, MinTimeout: 5 * time.Second, Env: []string{"VXA_GUARD_DIR=" + guard}}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	runs := map[string]int{}
	entries, err := os.ReadDir(guard)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		runs[strings.SplitN(e.Name(), "-", 2)[0]]++
	}
	for _, m := range res.Mutants {
		if m.Status != report.Survived {
			t.Errorf("%s: %s, want survived", m.Key, m.Status)
		}
	}
	if len(runs) == 0 {
		t.Fatal("no mutant ran")
	}
	for id, n := range runs {
		if n > 2 {
			t.Errorf("mutant %s ran %d times, want at most 2: a slow clock survivor is rechecked once", id, n)
		}
	}
}

func TestASiteOnlyTheSuiteReachesThroughSharedStateIsNotUncovered(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/suitestate")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	killed := 0
	for _, m := range res.Mutants {
		if m.Function != "Scaled" {
			continue
		}
		if m.Status == report.NotCovered {
			t.Errorf("%s is not covered, but the full suite reaches it after TestSeed", m.Key)
		}
		if m.Status == report.Killed {
			killed++
		}
	}
	if killed == 0 {
		t.Fatal("no mutant of Scaled was killed")
	}
}

func TestFoldTestFlagsJoinsEveryValueFlagWithItsValue(t *testing.T) {
	got := foldTestFlags([]string{"-test.count=1", "-test.failfast", "-test.run", "^(TestA|TestB)$", "-test.coverprofile", "p.out", "-test.v"})
	want := []string{"-test.count=1", "-test.failfast", "-test.run=^(TestA|TestB)$", "-test.coverprofile=p.out", "-test.v"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := foldTestFlags([]string{"-test.run"}); !reflect.DeepEqual(got, []string{"-test.run"}) {
		t.Fatalf("a trailing flag without a value changed: %q", got)
	}
}

func TestATestBinaryReadingItsArgumentsSeesNoPositionalOne(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/argvread")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, m := range res.Mutants {
		if m.Function != "Execute" || !strings.HasPrefix(m.Original, "filepath.Base(") {
			continue
		}
		seen++
		if m.Status == report.Killed {
			t.Errorf("%s killed: go test passes no positional argument to the test binary, so the mutant survives there", m.Key)
		}
	}
	if seen == 0 {
		t.Fatal("no mutant of the binary name test in Execute")
	}
}
