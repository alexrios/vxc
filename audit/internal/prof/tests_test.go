package prof

import (
	"path/filepath"
	"strings"
	"testing"
)

func profileFixture(t *testing.T) *Result {
	t.Helper()
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"."}, Jobs: 2, Repeat: 3, Isolate: true})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func byName(res *Result, name string) *TestProfile {
	for _, t := range res.Tests {
		if t.Name == name {
			return t
		}
	}
	return nil
}

func TestPerTestProfileAttributesCostToTheRightTest(t *testing.T) {
	res := profileFixture(t)
	if len(res.Tests) != 3 {
		t.Fatalf("tests = %d, want 3", len(res.Tests))
	}
	slow, fast := byName(res, "TestSlow"), byName(res, "TestFast")
	if slow == nil || fast == nil {
		t.Fatal("missing TestSlow or TestFast")
	}
	if !slow.Passed || !fast.Passed {
		t.Fatalf("tests failed: %s %s", slow.Output, fast.Output)
	}
	if slow.AllocBytes < 20*fast.AllocBytes {
		t.Errorf("alloc slow=%d fast=%d: want slow far above fast", slow.AllocBytes, fast.AllocBytes)
	}
	if !topHas(slow.cpu, "cpu", "regexp") {
		t.Errorf("TestSlow cpu profile has no regexp function: %v", slow.TopCPU)
	}
	if topHas(fast.cpu, "cpu", "regexp.") {
		t.Errorf("TestFast cpu profile has regexp frames: %v", fast.TopCPU)
	}
	if !topHas(slow.mem, "alloc_space", "SlowRegexp") {
		t.Errorf("TestSlow alloc profile misses SlowRegexp: %v", slow.TopAlloc)
	}
}

func topHas(p *Profile, col, sub string) bool {
	for _, s := range p.Top(p.TypeIndex(col)) {
		if strings.Contains(s.Name, sub) && s.Cum > 0 {
			return true
		}
	}
	return false
}

func TestWhoPaysListsOnlyTestsThatCallTheFunction(t *testing.T) {
	res := profileFixture(t)
	payers := res.WhoPays("fixture.SlowRegexp")
	var tests []string
	for _, p := range payers {
		tests = append(tests, p.Test)
	}
	if len(payers) < 2 || !strings.HasSuffix(payers[0].Test, "TestSlow") {
		t.Fatalf("payers = %v, want TestSlow first", tests)
	}
	for _, p := range payers {
		if strings.HasSuffix(p.Test, "TestFast") {
			t.Errorf("TestFast pays for SlowRegexp: %v", tests)
		}
	}
}

func TestProfileRoundTripsThroughEncodeAndDecode(t *testing.T) {
	res := profileFixture(t)
	merged := res.Merged()
	var buf strings.Builder
	if err := merged.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := Decode([]byte(buf.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Samples) != len(merged.Samples) || len(back.SampleTypes) != 3 {
		t.Fatalf("samples %d/%d types %d", len(back.Samples), len(merged.Samples), len(back.SampleTypes))
	}
	if a, b := merged.Total(1), back.Total(1); a != b || a == 0 {
		t.Errorf("alloc total %d != %d", a, b)
	}
	if len(back.Samples[0].Labels) != 1 || back.Samples[0].Labels[0].Key != "test" {
		t.Errorf("labels lost: %v", back.Samples[0].Labels)
	}
}

func TestCPUProfileRunCarriesNoMemoryProfiling(t *testing.T) {
	args := strings.Join(RunSpec{Run: "^TestX$", CPU: "x.cpu", Count: 2}.args(), " ")
	if !strings.Contains(args, "-test.cpuprofile x.cpu") || strings.Contains(args, "memprofile") {
		t.Errorf("cpu run args = %q, want cpuprofile only", args)
	}
	mem := strings.Join(RunSpec{Run: "^TestX$", Mem: "x.mem", MemRate: 4096}.args(), " ")
	if strings.Contains(mem, "cpuprofile") || !strings.Contains(mem, "-test.memprofilerate 4096") {
		t.Errorf("mem run args = %q", mem)
	}
}

func TestReadProfileOfAMissingFileIsEmpty(t *testing.T) {
	p, err := readProfile(filepath.Join(t.TempDir(), "absent.cpu"))
	if err != nil || len(p.Samples) != 0 {
		t.Fatalf("profile = %v err = %v, want empty", p, err)
	}
}

func TestNoAllocSkipsTheAllocationRun(t *testing.T) {
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"."}, Jobs: 2, NoAlloc: true, Isolate: true})
	if err != nil {
		t.Fatal(err)
	}
	slow := byName(res, "TestSlow")
	if slow == nil || slow.AllocBytes != 0 || len(slow.TopAlloc) != 0 || slow.CPUNanos == 0 {
		t.Fatalf("TestSlow = %+v, want cpu only", slow)
	}
}

func labResult(t *testing.T, o Options) *Result {
	t.Helper()
	o.Root, o.Patterns = fixtureRoot(t), []string{"./lab"}
	res, err := ProfileTests(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestLabeledRunChargesGoroutinesAndParallelSubtestsToTheirTest(t *testing.T) {
	res := labResult(t, Options{Jobs: 2, NoAlloc: true})
	if res.Isolated {
		t.Fatal("default run must be labeled")
	}
	for _, name := range []string{"TestGoroutine", "TestParallelSub", "TestExternal"} {
		tp := byName(res, name)
		if tp == nil || tp.CPUNanos == 0 || !topHas(tp.cpu, "cpu", "lab.Burn") {
			t.Errorf("%s = %+v, want CPU in lab.Burn", name, tp)
		}
	}
	if idle := byName(res, "TestIdle"); idle == nil || topHas(idle.cpu, "cpu", "lab.Burn") {
		t.Errorf("TestIdle = %+v, want no Burn", idle)
	}
	if len(res.Tests) != 5 {
		t.Errorf("tests = %d, want 5 with none lost", len(res.Tests))
	}
}

func TestLabeledRunMarksTheFailingTestOnly(t *testing.T) {
	res := labResult(t, Options{Jobs: 2, NoAlloc: true})
	for _, tp := range res.Tests {
		if want := tp.Name != "TestFails"; tp.Passed != want {
			t.Errorf("%s passed = %v, want %v", tp.Name, tp.Passed, want)
		}
	}
	if f := byName(res, "TestFails"); f == nil || !strings.Contains(f.Output, "expected failure") {
		t.Errorf("TestFails output missing the failure message")
	}
}

func TestLabeledWallPerTestIsRecordedAndSharedCPUIsSeparate(t *testing.T) {
	res := labResult(t, Options{Jobs: 2, Repeat: 2, NoAlloc: true})
	g := byName(res, "TestGoroutine")
	if g == nil || g.MedianWallMS() <= 0 {
		t.Fatalf("TestGoroutine wall = %+v", g)
	}
	for _, s := range res.Shared {
		if s.Name != sharedName {
			t.Errorf("shared name = %q", s.Name)
		}
	}
}

func TestLabeledAndIsolatedAgreeOnTheTopFunctionOfEachTest(t *testing.T) {
	lab := labResult(t, Options{Jobs: 2, NoAlloc: true})
	iso := labResult(t, Options{Jobs: 2, Isolate: true, NoAlloc: true})
	if len(lab.Tests) != len(iso.Tests) {
		t.Fatalf("tests lab=%d isolated=%d", len(lab.Tests), len(iso.Tests))
	}
	for _, it := range iso.Tests {
		lt := byName(lab, it.Name)
		if lt == nil {
			t.Fatalf("%s lost in labeled mode", it.Name)
		}
		if len(it.TopCPU) > 0 && it.TopCPU[0].Name == "fixture/lab.Burn" && (len(lt.TopCPU) == 0 || lt.TopCPU[0].Name != it.TopCPU[0].Name) {
			t.Errorf("%s top lab=%v isolated=%v", it.Name, lt.TopCPU, it.TopCPU)
		}
	}
}

func TestSplitByLabelKeepsEverySample(t *testing.T) {
	p := &Profile{SampleTypes: []ValueType{{"cpu", "nanoseconds"}}, Samples: []Sample{
		{Values: []int64{1}, Labels: []Label{{"k", "a"}}},
		{Values: []int64{2}, Labels: []Label{{"k", "b"}, {"x", "y"}}},
		{Values: []int64{4}},
	}}
	parts := p.SplitByLabel("k")
	if parts["a"].Total(0) != 1 || parts["b"].Total(0) != 2 || parts[""].Total(0) != 4 {
		t.Fatalf("parts = %v", parts)
	}
	if got := parts["b"].Samples[0].Labels; len(got) != 1 || got[0].Key != "x" {
		t.Errorf("labels = %v, want the split key removed", got)
	}
}

func TestParseLabeledOutputReadsWallAndStatus(t *testing.T) {
	out := "=== RUN   TestA\nvxprof-wall TestA 5000000\n--- PASS: TestA (0.01s)\n--- FAIL: TestB (0.00s)\n    --- FAIL: TestB/sub (0.00s)\nvxprof-wall TestA 1000000\n"
	walls, st := parseLabeledOutput(out)
	if walls["TestA"] != 6000000 || st["TestA"] != statusPass || st["TestB"] != statusFail || len(st) != 2 {
		t.Fatalf("walls=%v status=%v", walls, st)
	}
}

func TestLabelPathsAreStableForTheSameSourceAndChangeWithIt(t *testing.T) {
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./lab"}}.withDefaults())
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("pkgs = %v err = %v", pkgs, err)
	}
	pkg := pkgs[0]
	dir, bin := labelDir(pkg), labelBinary(pkg, "")
	if dir != labelDir(pkg) || bin != labelBinary(pkg, "") {
		t.Fatal("same package must map to the same paths, or the Go build cache relinks every run")
	}
	if labelBinary(pkg, "") == labelBinary(pkg, "x") {
		t.Error("tags must change the binary path")
	}
	other := pkg
	other.TestGoFiles = []string{"lab_test.go"}
	other.XTestGoFiles = nil
	if labelDir(pkg) == labelDir(other) {
		t.Error("a different set of test files must change the overlay directory")
	}
}
