package prof

import (
	"github.com/versatile-sh/vxc/audit/internal/engine"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVariesCauseNamesTheStackThatMovesMost(t *testing.T) {
	runs := []map[string]int64{
		{"64 < sync.(*Pool).pinSlow < regexp.newBitState": 64, "48 < pkg.Test": 48},
		{"64 < sync.(*Pool).pinSlow < regexp.newBitState": 0, "48 < pkg.Test": 48},
		{"64 < sync.(*Pool).pinSlow < regexp.newBitState": 64, "48 < pkg.Test": 48},
	}
	got := variesCause(runs)
	if !strings.HasPrefix(got, "pool: 64 < sync.(*Pool).pinSlow") {
		t.Errorf("cause = %q, want the pool stack", got)
	}
}

func TestVariesCauseClassesAndStableRuns(t *testing.T) {
	cases := map[string]string{
		"13568 < testing.(*matcher).unique < testing.(*matcher).fullName": "lazy-init or map layout: ",
		"16 < pkg.TestA":   "tiny block: ",
		"2048 < pkg.TestA": "other: ",
	}
	for stack, want := range cases {
		got := variesCause([]map[string]int64{{stack: 1}, {stack: 0}})
		if !strings.HasPrefix(got, want) {
			t.Errorf("%s: cause = %q, want prefix %q", stack, got, want)
		}
	}
	if got := variesCause([]map[string]int64{{"8 < a": 8}, {"8 < a": 8}}); got != "" {
		t.Errorf("stable runs have cause %q", got)
	}
}

func TestAllocStableIsIdenticalAcrossExecutions(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary five times")
	}
	root := fixtureRoot(t)
	var first map[string][2]int64
	for i := range 5 {
		res, err := ProfileTests(t.Context(), Options{Root: root, Patterns: []string{"./warmpool"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][2]int64{}
		for _, tp := range res.Tests {
			if !tp.AllocStable {
				t.Fatalf("run %d: %s has no alloc_stable", i, tp.Name)
			}
			if tp.AllocStableVaries {
				t.Fatalf("run %d: %s varies inside one execution set: %s", i, tp.Name, tp.AllocStableCause)
			}
			got[tp.Name] = [2]int64{tp.AllocStableBytes, tp.AllocStableObjs}
		}
		if first == nil {
			first = got
			if got["TestLazyTable"][0] < 1000 || got["TestLazyTable"][0] >= 1000+64*512 {
				t.Fatalf("lazy init leaked into the stable number: %v", got)
			}
			continue
		}
		if !maps.Equal(first, got) {
			t.Fatalf("execution %d: alloc_stable %v differs from %v", i, got, first)
		}
	}
}

func TestApplyStableFlagsVariationWithNamedCause(t *testing.T) {
	stable := &allocSeries{bytes: []float64{100, 100, 100, 100}, objects: []float64{3, 3, 3, 3}, procs: 2}
	tp := &TestProfile{}
	stable.applyStable(tp)
	if tp.AllocStableVaries || tp.AllocStableBytes != 100 || tp.AllocStableObjs != 3 {
		t.Fatalf("stable series: %+v", tp)
	}
	moving := &allocSeries{bytes: []float64{100, 116, 100}, objects: []float64{3, 4, 3}, procs: 2, why: stableWhy("tiny", "regexp.compile")}
	tp = &TestProfile{}
	moving.applyStable(tp)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "tiny block: ") || !strings.Contains(tp.AllocStableCause, "regexp.compile") {
		t.Fatalf("moving series: varies=%v cause=%q", tp.AllocStableVaries, tp.AllocStableCause)
	}
	if tp.AllocStableBytes != 100 {
		t.Fatalf("reported value must be the first pass, got %d", tp.AllocStableBytes)
	}
	bare := &allocSeries{bytes: []float64{1, 2}, objects: []float64{1, 1}}
	tp = &TestProfile{}
	bare.applyStable(tp)
	if !tp.AllocStableVaries || tp.AllocStableCause == "" {
		t.Fatalf("a varying series always carries a cause: %+v", tp)
	}
}

func TestCollectAllocStableReadsPassesAndCause(t *testing.T) {
	c := &labeledCollect{
		Dir:     t.TempDir(),
		Run:     -1,
		Options: Options{Runs: 1},
		Tests:   map[string]*TestProfile{"TestA": {}, "TestB": {}},
		Output: stableMarker + "TestA 100 3 0\n" + stableMarker + "TestA 116 4 0\n" +
			stableWhyMarker + "TestA tiny regexp.compile<mux.TestA\n" +
			stableMarker + "TestB 50 2 0\n" + stableMarker + "TestB 50 2 0\n",
	}
	if err := collectAllocStable(c); err != nil {
		t.Fatal(err)
	}
	a, b := c.Tests["TestA"], c.Tests["TestB"]
	if !a.AllocStableVaries || !strings.Contains(a.AllocStableCause, "regexp.compile") {
		t.Errorf("TestA: %+v", a)
	}
	if b.AllocStableBytes != 50 || !strings.HasPrefix(b.AllocStableCause, "unverified: ") {
		t.Errorf("TestB: %+v", b)
	}
}

func TestApplyStableFlagsRandomNamesEvenWhenPassesAgree(t *testing.T) {
	s := &allocSeries{bytes: []float64{100}, objects: []float64{3}, procs: 1, why: stableWhy("random", "os.nextRandom")}
	tp := &TestProfile{}
	s.applyStable(tp)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "random: ") {
		t.Errorf("varies = %v, cause = %q", tp.AllocStableVaries, tp.AllocStableCause)
	}
}

func TestAllocStableFlagsTestsThatGenerateRandomNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./randname"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name == "TestTempName"
		if tp.AllocStableVaries != want {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
	}
}

func TestAllocChargesGoroutinesTheTestStarted(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./goalloc"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.AllocBytes < 1<<20 || tp.AllocStableBytes < 1<<20 {
			t.Errorf("%s: alloc = %d, stable = %d, want at least 1 MiB from its goroutine", tp.Name, tp.AllocBytes, tp.AllocStableBytes)
		}
	}
}

func TestAllocStableFlagsDifferencesBetweenExecutions(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	t.Setenv("VXFIX_MARK", filepath.Join(t.TempDir(), "mark"))
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./procvary"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name == "TestSizeDependsOnProcess"
		if tp.AllocStableVaries != want {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
		if want && !strings.HasPrefix(tp.AllocStableCause, "process: ") {
			t.Errorf("cause = %q", tp.AllocStableCause)
		}
	}
}

func TestStableStagesConfirmThenRepeatOnlyWhatMoved(t *testing.T) {
	tests := map[string]*TestProfile{
		"TestLight":  {AllocObjects: 100},
		"TestMid":    {AllocObjects: stableSingleObject},
		"TestSlow":   {AllocObjects: 100, WallMS: []float64{stableSlowWallMS}},
		"TestHeavy":  {AllocObjects: stableSkipObjects},
		"(shared)":   {AllocObjects: 1},
		"TestLight2": {},
	}
	none := func(string) bool { return false }
	first := stableBatchesFor(tests, 0, none)
	if len(first) != 2 || first[0].count != stableFirstCount || first[1].count != stableHeavyCount || !first[1].heavy || first[0].run != "^(TestLight|TestLight2)$" || first[1].run != "^(TestMid|TestSlow)$" {
		t.Fatalf("first stage batches = %+v", first)
	}
	moved := func(n string) bool { return n == "TestLight2" || n == "TestSlow" }
	second := stableBatchesFor(tests, 1, moved)
	if len(second) != 2 || second[0].count != stableNextCount || second[0].run != "^(TestLight)$" || second[1].run != "^(TestMid)$" {
		t.Errorf("second stage batches = %+v", second)
	}
	more := stableBatchesFor(tests, 2, moved)
	if len(more) != 2 || more[0].count != stableMoreCount || more[0].run != "^(TestLight2)$" || more[1].count != stableMoreHeavy || more[1].run != "^(TestSlow)$" {
		t.Errorf("third stage batches = %+v", more)
	}
	if got := stableBatchesFor(tests, 2, none); len(got) != 0 {
		t.Errorf("a third stage ran although nothing moved: %+v", got)
	}
	if got := stableBatchesFor(tests, 1, func(string) bool { return true }); len(got) != 0 {
		t.Errorf("a second stage ran although every test was already flagged: %+v", got)
	}
	if tests["TestHeavy"].AllocStableSkipped == "" || tests["TestMid"].AllocStableSkipped != "" {
		t.Errorf("skip markers: heavy %q, mid %q", tests["TestHeavy"].AllocStableSkipped, tests["TestMid"].AllocStableSkipped)
	}
}

func TestStableValueThatDiffersFromTheLastExecutionIsFlagged(t *testing.T) {
	cacheRoot = t.TempDir()
	t.Cleanup(func() { cacheRoot = "" })
	bin := filepath.Join(t.TempDir(), "x.test")
	if err := os.WriteFile(bin, []byte("binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(b int64) *TestProfile {
		tp := &TestProfile{AllocStable: true, AllocStableBytes: b, AllocStableObjs: 3}
		flagChangesSinceLastExecution(bin, map[string]*TestProfile{"TestA": tp})
		return tp
	}
	if tp := run(100); tp.AllocStableVaries {
		t.Fatalf("a first execution was flagged: %+v", tp)
	}
	if tp := run(100); tp.AllocStableVaries {
		t.Fatalf("an unchanged value was flagged: %+v", tp)
	}
	tp := run(116)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "process: ") || !strings.Contains(tp.AllocStableCause, "100 B") {
		t.Errorf("a changed value went unflagged: %+v", tp)
	}
	other := filepath.Join(t.TempDir(), "y.test")
	if err := os.WriteFile(other, []byte("rebuilt"), 0o700); err != nil {
		t.Fatal(err)
	}
	tq := &TestProfile{AllocStable: true, AllocStableBytes: 500, AllocStableObjs: 9}
	flagChangesSinceLastExecution(other, map[string]*TestProfile{"TestA": tq})
	if tq.AllocStableVaries {
		t.Errorf("another build inherited the history: %+v", tq)
	}
}

func TestParseStableTimeReadsTheLastPass(t *testing.T) {
	out := "x\n" + stableTimeMarker + "1500 2000 300 1\n" + stableTimeMarker + "1500 5000 700 2\n"
	p := parseStableTime(out)
	if p.InitMS != 1.5 || p.SettleMS != 5 || p.ReadMS != 0.7 || p.Passes != 2 {
		t.Errorf("parsed %+v", p)
	}
}

func TestProfileTestsReportsWhereEachPackageSpentItsWall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./warmpool"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Timings) != 1 || len(res.Timings[0].Stable) < stableProcesses {
		t.Fatalf("timings = %+v", res.Timings)
	}
	stages := map[int]bool{}
	for _, p := range res.Timings[0].Stable {
		stages[p.Stage] = true
		if p.Passes < 1 || p.Count < 2 || p.Tests < 1 {
			t.Errorf("process timing = %+v", p)
		}
	}
	if !stages[0] || !stages[1] {
		t.Errorf("the confirm and repeat stages did not both run: %v", stages)
	}
}

func TestApplyStableReportsTheMostFrequentSampleAndItsRange(t *testing.T) {
	s := &allocSeries{bytes: []float64{116, 100, 100, 116, 100, 132}, objects: []float64{4, 3, 3, 4, 3, 5}, procs: 2}
	tp := &TestProfile{}
	s.applyStable(tp)
	if tp.AllocStableBytes != 100 || tp.AllocStableObjs != 3 || tp.AllocStableSamples != 6 || tp.AllocStableBytesMax != 132 || tp.AllocStableObjsMax != 5 {
		t.Errorf("mode and range: %+v", tp)
	}
	if !tp.AllocStableVaries || tp.AllocStableCause == "" {
		t.Errorf("a series whose samples disagree must be flagged with a cause: varies = %v, cause = %q", tp.AllocStableVaries, tp.AllocStableCause)
	}
	for _, minority := range []*allocSeries{
		{bytes: []float64{100, 100, 100, 100, 100, 100, 100, 100, 100, 116}, objects: []float64{3, 3, 3, 3, 3, 3, 3, 3, 3, 4}, procs: 2},
		{bytes: []float64{100, 116, 116, 116, 116, 116, 116, 116, 116, 116}, objects: []float64{3, 4, 4, 4, 4, 4, 4, 4, 4, 4}, procs: 2},
	} {
		tm := &TestProfile{}
		minority.applyStable(tm)
		if !tm.AllocStableVaries || tm.AllocStableCause == "" {
			t.Errorf("one dissenting sample in ten went unflagged: %+v", tm)
		}
	}
	tie := &allocSeries{bytes: []float64{116, 100}, objects: []float64{4, 3}, procs: 2}
	tq := &TestProfile{}
	tie.applyStable(tq)
	if tq.AllocStableBytes != 100 {
		t.Errorf("a tie must report the smaller sample, got %d", tq.AllocStableBytes)
	}
}

func TestApplyStableNeverReportsASingleSampleUnflagged(t *testing.T) {
	one := &allocSeries{bytes: []float64{100}, objects: []float64{3}, procs: 2}
	tp := &TestProfile{}
	one.applyStable(tp)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "unverified: ") {
		t.Errorf("single sample: varies = %v, cause = %q", tp.AllocStableVaries, tp.AllocStableCause)
	}
}

func TestAllocStableStopsAtThePassThatSpendsTheBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	old := stableBudget
	stableBudget = 1
	t.Cleanup(func() { stableBudget = old })
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./napbudget"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.AllocStableSamples < stableProcesses || tp.AllocStableSamples >= stableMinSamples {
			t.Errorf("%s: %d samples, want at least one per process and fewer than %d once the budget is spent", tp.Name, tp.AllocStableSamples, stableMinSamples)
		}
		if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "unverified: ") {
			t.Errorf("%s: %d samples reported unflagged (%q), want unverified", tp.Name, tp.AllocStableSamples, tp.AllocStableCause)
		}
	}
}

func TestAllocStableTakesEverySampleWithinTheBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./warmpool"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	want := stableFirstCount - 1 + stableNextCount - 1
	for _, tp := range res.Tests {
		if tp.AllocStableSamples != want {
			t.Errorf("%s: %d samples, want %d", tp.Name, tp.AllocStableSamples, want)
		}
	}
}

func TestApplyStableNeverReportsASingleProcessValueUnflagged(t *testing.T) {
	one := &allocSeries{bytes: []float64{100, 100, 100}, objects: []float64{3, 3, 3}, procs: 1}
	tp := &TestProfile{}
	one.applyStable(tp)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "unverified: ") {
		t.Errorf("single process: varies = %v, cause = %q", tp.AllocStableVaries, tp.AllocStableCause)
	}
}

func TestAllocStableFlagsMidTierDifferencesBetweenExecutions(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	t.Setenv("VXFIX_MARK", filepath.Join(t.TempDir(), "mark"))
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./midvary"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.AllocObjects < stableSingleObject {
			t.Fatalf("%s allocates %d objects: not in the mid tier", tp.Name, tp.AllocObjects)
		}
		want := tp.Name == "TestMidSizeDependsOnProcess"
		if tp.AllocStableVaries != want {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
		if want && !strings.HasPrefix(tp.AllocStableCause, "process: ") {
			t.Errorf("cause = %q", tp.AllocStableCause)
		}
	}
}

func TestAllocStableStartsEveryTestOnAFreshTinyBlock(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./tinyshare"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.AllocStableVaries || tp.AllocStableObjs != 1 || tp.AllocStableBytes != 16 {
			t.Errorf("%s: stable = %d B / %d objs, varies = %v (%s), want 16 B / 1 obj fixed", tp.Name, tp.AllocStableBytes, tp.AllocStableObjs, tp.AllocStableVaries, tp.AllocStableCause)
		}
	}
}

func TestApplyStableNamesGCWhenAMovingTestRanCycles(t *testing.T) {
	moving := &allocSeries{bytes: []float64{1000, 1176}, objects: []float64{30, 41}, procs: 2, gcs: 5}
	tp := &TestProfile{AllocCause: "other: 178464 < html.(*Tokenizer).Token"}
	moving.applyStable(tp)
	if !tp.AllocStableVaries || !strings.HasPrefix(tp.AllocStableCause, "gc: ") || !strings.Contains(tp.AllocStableCause, "html.(*Tokenizer).Token") {
		t.Errorf("varies = %v, cause = %q", tp.AllocStableVaries, tp.AllocStableCause)
	}
	if strings.Contains(tp.AllocStableCause, "178464") {
		t.Errorf("the size discriminator leaked into the cause: %q", tp.AllocStableCause)
	}
	still := &allocSeries{bytes: []float64{1000, 1000, 1000, 1000}, objects: []float64{30, 30, 30, 30}, procs: 2, gcs: 5}
	tq := &TestProfile{}
	still.applyStable(tq)
	if tq.AllocStableVaries || tq.AllocStableCause != "" {
		t.Errorf("a steady test was flagged: %q", tq.AllocStableCause)
	}
	idle := &allocSeries{bytes: []float64{1000, 1016}, objects: []float64{30, 31}, procs: 2}
	tr := &TestProfile{AllocCause: "other: x"}
	idle.applyStable(tr)
	if strings.HasPrefix(tr.AllocStableCause, "gc: ") {
		t.Errorf("a test without GC cycles was blamed on the GC: %q", tr.AllocStableCause)
	}
}

func TestCollectAllocStableCarriesGCCyclesOfEachTest(t *testing.T) {
	c := &labeledCollect{
		Dir:     t.TempDir(),
		Run:     -1,
		Options: Options{Runs: 1},
		Tests:   map[string]*TestProfile{"TestA": {}},
		Output:  stableMarker + "TestA 100 3 4\n" + stableMarker + "TestA 116 4 6\n",
	}
	if err := collectAllocStable(c); err != nil {
		t.Fatal(err)
	}
	if got := c.Tests["TestA"].AllocStableCause; !strings.HasPrefix(got, "gc: ") {
		t.Errorf("cause = %q", got)
	}
}

func TestFreshHomeIsEmptyAndAsLongAsTheRealOne(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	realHome := filepath.Join(tmp, "a-real-home-directory")
	elsewhere := filepath.Join(tmp, "elsewhere-share-directory")
	t.Setenv("HOME", realHome)
	t.Setenv("XDG_CACHE_HOME", realHome+"/.cache")
	t.Setenv("XDG_DATA_HOME", elsewhere)
	t.Setenv("XDG_CONFIG_HOME", "")
	a, cleanA := freshHome(t.Context())
	b, cleanB := freshHome(t.Context())
	defer cleanB()
	home := envValue(a, "HOME")
	if len(home) != len(realHome) || home == envValue(b, "HOME") || filepath.Dir(home) != tmp {
		t.Errorf("home %q, other %q: want distinct directories under %s as long as %q", home, envValue(b, "HOME"), tmp, realHome)
	}
	if got := envValue(a, "XDG_CACHE_HOME"); got != home+"/.cache" {
		t.Errorf("XDG_CACHE_HOME = %q, want the real suffix kept under the new home", got)
	}
	if got := envValue(a, "XDG_DATA_HOME"); len(got) != len(elsewhere) || !strings.HasPrefix(got, home) {
		t.Errorf("XDG_DATA_HOME = %q, want a directory under the home as long as the real one", got)
	}
	if got := envValue(a, "XDG_CONFIG_HOME"); got != "" {
		t.Errorf("XDG_CONFIG_HOME = %q, want it left unset", got)
	}
	if got := envValue(a, "TMPDIR"); got != "" {
		t.Errorf("TMPDIR = %q, want the real value untouched", got)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			t.Errorf("home holds a file: %s", e.Name())
		}
	}
	cleanA()
	if _, err := os.Stat(home); err == nil {
		t.Errorf("cleanup left %s", home)
	}
}

func TestExactAndStableRunsSeeAnIsolatedHome(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	log := filepath.Join(t.TempDir(), "env.log")
	t.Setenv("VXFIX_ENVLOG", log)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	realHome := filepath.Join(tmp, "a-real-home-directory")
	t.Setenv("HOME", realHome)
	if _, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./envprobe"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Fields(string(data))
	if len(lines) < 3 {
		t.Fatalf("too few runs logged: %q", lines)
	}
	for _, l := range lines {
		home, tmpdir, _ := strings.Cut(l, "|")
		if home == realHome || len(home) != len(realHome) || tmpdir != tmp {
			t.Errorf("a process saw %q, want an isolated home of the real length and the real TMPDIR", l)
		}
	}
}

func TestPinnedExactChildSeesTheGOMAXPROCSOfAnUnpinnedRun(t *testing.T) {
	if testing.Short() || len(allowedCPUs()) < 2 {
		t.Skip("needs a fixture build and two cpus")
	}
	os.Unsetenv("GOMAXPROCS")
	log := filepath.Join(t.TempDir(), "procs.log")
	t.Setenv("VXFIX_PROCLOG", log)
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./procprobe"}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("%v %v", pkgs, err)
	}
	bin := filepath.Join(t.TempDir(), "p.test")
	if err := engine.BuildTest(t.Context(), root, pkgs[0].ImportPath, "", "", bin); err != nil {
		t.Fatal(err)
	}
	if _, err := Exec(t.Context(), RunSpec{Binary: bin, Dir: pkgs[0].Dir, Run: "^Test", Count: 1, Native: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := ProfileTests(t.Context(), Options{Root: root, Patterns: []string{"./procprobe"}, Jobs: 1, TopN: 3, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(string(data))
	if len(got) != 2 || got[0] != got[1] {
		t.Errorf("unpinned run and pinned exact saw GOMAXPROCS %v", got)
	}
}

func TestAllocStablePrintsTheNativeRangeOfATestThatMovesInNativeToo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./pidsize"}, Jobs: 1, TopN: 3, AllocStable: true, AllocNativeAll: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		switch tp.Name {
		case "TestSizeFollowsTheProcessID":
			n := tp.AllocNative
			if n == nil || n.Runs != nativeRangeRuns || !n.Varies() || n.BytesMax <= n.BytesMin {
				t.Fatalf("native range = %+v, want %d runs that differ", n, nativeRangeRuns)
			}
			var b strings.Builder
			prettyTest(&b, tp, true, 3)
			if !strings.Contains(b.String(), "varies in native too: ") {
				t.Errorf("output lacks the native range:\n%s", b.String())
			}
		case "TestSizeFixed":
			if tp.AllocStableVaries || tp.AllocNative != nil {
				t.Errorf("a stable test must not run native: varies %v native %+v", tp.AllocStableVaries, tp.AllocNative)
			}
		}
	}
}

func TestAllocStableSaysStableInNativeWhenOnlyVxprofMoved(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	t.Setenv("VXFIX_MARK", filepath.Join(t.TempDir(), "mark"))
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./procvary"}, Jobs: 1, TopN: 3, AllocStable: true, AllocNativeAll: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.Name != "TestSizeDependsOnProcess" {
			continue
		}
		if tp.AllocNative == nil || tp.AllocNative.Varies() {
			t.Fatalf("native range = %+v, want a stable native value", tp.AllocNative)
		}
		if !strings.HasPrefix(tp.AllocNative.String(), "stable in native: ") {
			t.Errorf("verdict = %q", tp.AllocNative)
		}
	}
}

func TestNativeRangeWidensToTheLowestAndHighestRun(t *testing.T) {
	var n NativeRange
	n.add(100, 5)
	n.add(90, 6)
	n.add(100, 5)
	if n.Runs != 3 || n.BytesMin != 90 || n.BytesMax != 100 || n.ObjectsMin != 5 || n.ObjectsMax != 6 || !n.Varies() {
		t.Errorf("range = %+v", n)
	}
	if got := n.String(); got != "varies in native too: 90..100 B, 5..6 objects over 3 runs" {
		t.Errorf("string = %q", got)
	}
}

func TestRiskyMarkerNamesTheSiteWithoutFlaggingVariation(t *testing.T) {
	s := &allocSeries{bytes: []float64{8, 8, 8, 8}, objects: []float64{1, 1, 1, 1}, procs: 2, risky: "runtime.acquireSudog"}
	tp := &TestProfile{}
	s.applyStable(tp)
	if tp.AllocTiming != "runtime.acquireSudog" || tp.AllocStableVaries {
		t.Errorf("timing %q varies %v: a risky test that agrees stays unflagged but names its site", tp.AllocTiming, tp.AllocStableVaries)
	}
}

func TestAllocStableFlagsATestWhoseAllocationFollowsATimerWithoutResamplingIt(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./timing"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	const resampleCeiling = 0
	resampled := 0
	for _, tp := range res.Tests {
		if tp.AllocStableSamples > stableFirstCount-1+stableNextCount-1 {
			resampled++
		}
		if tp.Name == "TestWaitsOnTimer" && tp.AllocTiming == "" {
			t.Errorf("timing %q, samples %d: want a flagged site", tp.AllocTiming, tp.AllocStableSamples)
		}
		if tp.Name != "TestWaitsOnTimer" && (tp.AllocTiming != "" || tp.AllocNative != nil) {
			t.Errorf("%s: timing %q native %+v: a plain test must not be flagged", tp.Name, tp.AllocTiming, tp.AllocNative)
		}
	}
	if resampled > resampleCeiling {
		t.Errorf("%d of %d tests were resampled, ceiling %d: a change that resamples the plain tests regresses the stable wall", resampled, len(res.Tests), resampleCeiling)
	}
}

func TestStageTwoTakesOnlyTheSettledTestsOfAMixedPackage(t *testing.T) {
	tests := map[string]*TestProfile{}
	for i := range 40 {
		tests["TestPlain"+strconv.Itoa(i)] = &TestProfile{AllocObjects: 100}
	}
	moved := map[string]bool{"TestPlain3": true, "TestPlain17": true}
	more := stableBatchesFor(tests, 2, func(name string) bool { return moved[name] })
	n := 0
	for _, b := range more {
		n += strings.Count(b.run, "|") + 1
	}
	if n != len(moved) {
		t.Errorf("stage 2 holds %d tests, want exactly the %d settled ones", n, len(moved))
	}
}

func TestNativeCheckRunsOnlyForVariationWithoutAProvenCause(t *testing.T) {
	cases := map[string]struct {
		t    TestProfile
		want bool
	}{
		"timing":     {TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "timing: allocation depends on scheduling"}, false},
		"tiny":       {TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "tiny block: shared"}, false},
		"gc":         {TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "gc: cycle"}, false},
		"process":    {TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "process: address"}, true},
		"unverified": {TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "unverified: few samples"}, true},
		"risky only": {TestProfile{AllocStable: true, AllocTiming: "time.AfterFunc"}, false},
		"stable":     {TestProfile{AllocStable: true}, false},
	}
	for name, c := range cases {
		if got := needsNativeCheck(&c.t, false); got != c.want {
			t.Errorf("%s: needsNativeCheck = %v, want %v", name, got, c.want)
		}
	}
}

func TestNativeCheckAllCoversEveryVaryingTest(t *testing.T) {
	tp := TestProfile{AllocStable: true, AllocStableVaries: true, AllocStableCause: "timing: allocation depends on scheduling"}
	if !needsNativeCheck(&tp, true) || needsNativeCheck(&TestProfile{AllocStable: true}, true) {
		t.Error("the all-tests mode must pick exactly the tests that vary")
	}
}

func TestExactRunDoesNotInheritStateLeftByAnEarlierInvocation(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	var got []int64
	for range 2 {
		res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./persist"}, Jobs: 1, TopN: 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, tp := range res.Tests {
			if tp.Name == "TestAllocationFollowsAFileInTheCacheDir" {
				got = append(got, tp.AllocBytes)
			}
		}
	}
	if len(got) != 2 || got[0] != got[1] || got[0] > 100000 {
		t.Errorf("exact bytes across two invocations = %v, want equal and without the persisted-state branch", got)
	}
	if _, err := os.Stat(filepath.Join(cache, "vxfix-persist")); err == nil {
		t.Error("the test wrote into the real cache dir instead of the isolated one")
	}
}

func TestCollectAllocStableKeepsPerSampleSeriesOnRequest(t *testing.T) {
	out := "\n" + stableMarker + "TestA 100 3 0\n\n" + stableMarker + "TestA 116 3 1\n"
	run := func(stage int) {
		tests := map[string]*TestProfile{"TestA": {}}
		if err := collectAllocStable(&labeledCollect{Run: stage, Dir: t.Name(), Output: out, Tests: tests}); err != nil {
			t.Fatal(err)
		}
		if err := collectAllocStable(&labeledCollect{Run: -1, Dir: t.Name(), Tests: tests}); err != nil {
			t.Fatal(err)
		}
		got := tests["TestA"].AllocStableSeries
		if stage == 0 && len(got) != 0 {
			t.Fatalf("series kept without the switch: %+v", got)
		}
		if stage == 1 && (len(got) != 2 || got[0] != (StableSample{Stage: 1, Pass: 1, Bytes: 100, Objects: 3}) || got[1] != (StableSample{Stage: 1, Pass: 2, Bytes: 116, Objects: 3, GCs: 1})) {
			t.Fatalf("series = %+v", got)
		}
	}
	run(0)
	t.Setenv(stableSeriesEnv, "1")
	run(1)
}

func TestAllocStableFlagsTestsThatCallTempDirThroughHelpersAndSubtests(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./tempcall"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name != "TestPlain"
		if tp.AllocStableVaries != want || want && !strings.HasPrefix(tp.AllocStableCause, "random: ") {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
	}
}

func TestTempEditsRouteTempCallsThroughTheHelper(t *testing.T) {
	src := "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc dir(tb testing.TB) string {\n\td, _ := os.MkdirTemp(\"\", \"x\")\n\treturn d + tb.TempDir()\n}\n\nfunc other(x fake) string { return x.TempDir() }\n"
	out, n := tempOnlyFile("p_test.go", []byte(src))
	got := string(out)
	for _, want := range []string{"vxprofMark(os.MkdirTemp)(\"\", \"x\")", "vxprofMark(tb).TempDir()", "var _ = os.Getpid", "x.TempDir()"} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten source lacks %q:\n%s", want, got)
		}
	}
	if n != 3 {
		t.Errorf("edits = %d, want 3", n)
	}
	if strings.Contains(got, "vxprofMark(x)") {
		t.Errorf("a receiver that is not a testing value must stay untouched:\n%s", got)
	}
}

func TestStableModeDoesNotDependOnWhetherStageTwoRan(t *testing.T) {
	confirm := func() *allocSeries {
		return &allocSeries{bytes: []float64{737120, 737120, 736960, 736960}, objects: []float64{1592, 1592, 1591, 1591}, stages: []int{0, 0, 1, 1}, procs: 2}
	}
	without := confirm()
	with := confirm()
	for range 5 {
		with.bytes = append(with.bytes, 75592)
		with.objects = append(with.objects, 1504)
		with.stages = append(with.stages, 2)
	}
	a, b := &TestProfile{}, &TestProfile{}
	without.applyStable(a)
	with.applyStable(b)
	if a.AllocStableBytes != b.AllocStableBytes || a.AllocStableObjs != b.AllocStableObjs {
		t.Fatalf("reported value moved with stage 2: %d/%d vs %d/%d", a.AllocStableBytes, a.AllocStableObjs, b.AllocStableBytes, b.AllocStableObjs)
	}
	if !b.AllocStableVaries || b.AllocStableBytesMax != 737120 {
		t.Fatalf("stage 2 must still flag the spread: %+v", b)
	}
}

func TestAllocStableFlagsTestsThatReachTheTimeSeededDiffChoice(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./cmp/cmpdiff"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name == "TestUsesTheDiffLibrary"
		if tp.AllocStableVaries != want || want && !strings.HasPrefix(tp.AllocStableCause, "random: ") {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
	}
}

func TestAllocStableFlagsTestsThatInsertIntoARandomlySeededTrie(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./hashtrie"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name == "TestInsertsIntoTheTrie"
		if tp.AllocStableVaries != want || want && !strings.HasPrefix(tp.AllocStableCause, "random: ") {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
	}
}

func TestAllocStableFlagsTestsThatRunAUserCallbackOverASliceDiff(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary")
	}
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./cmp/cmpcb"}, Jobs: 1, TopN: 3, AllocStable: true, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		want := tp.Name == "TestCallbackInsideSliceCompare"
		if tp.AllocStableVaries != want || want && !strings.HasPrefix(tp.AllocStableCause, "random: ") {
			t.Errorf("%s: varies = %v (%s), want %v", tp.Name, tp.AllocStableVaries, tp.AllocStableCause, want)
		}
	}
}
