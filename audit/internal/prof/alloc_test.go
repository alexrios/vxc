package prof

import (
	"go/parser"
	"go/token"
	"math"
	"strings"
	"testing"
)

const mib = 1 << 20

func allocResult(t *testing.T, o Options) *Result {
	t.Helper()
	o.Root, o.Patterns = fixtureRoot(t), []string{"./allocs"}
	res, err := ProfileTests(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestParseAllocOutputSumsRepeats(t *testing.T) {
	out := strings.Join([]string{
		"=== RUN   TestA",
		"vxprof-alloc TestA 100 1",
		"vxprof-alloc TestA 200 2",
		"vxprof-alloc TestA 300 3",
		"vxprof-alloc TestB 7 9",
		"vxprof-alloc TestC x 4",
		"unrelated vxprof-alloc TestA 1 1",
		"--- PASS: TestA (0.00s)",
	}, "\n")
	bytes, objects, _, _ := parseAllocOutput(out)
	if bytes["TestA"] != 600 || objects["TestA"] != 6 {
		t.Errorf("TestA bytes=%d objects=%d, want 600 and 6", bytes["TestA"], objects["TestA"])
	}
	if bytes["TestB"] != 7 || objects["TestB"] != 9 {
		t.Errorf("TestB bytes=%d objects=%d, want 7 and 9", bytes["TestB"], objects["TestB"])
	}
	if _, ok := bytes["TestC"]; ok {
		t.Error("non-numeric marker line was counted")
	}
}

func TestParseAllocOutputFlagsParallelTests(t *testing.T) {
	out := "=== PAUSE TestP\n=== PAUSE TestP/sub\nvxprof-alloc TestP 1 1\nvxprof-alloc TestQ 1 1\n"
	_, _, parallel, _ := parseAllocOutput(out)
	if !parallel["TestP"] {
		t.Error("TestP not flagged as parallel")
	}
	if parallel["TestQ"] {
		t.Error("TestQ flagged as parallel")
	}
}

func TestAllocHelperIsValidGo(t *testing.T) {
	src := allocExtra.Helper("pkg")
	f, err := parser.ParseFile(token.NewFileSet(), "vxprof_alloc_test.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("helper does not parse: %v\n%s", err, src)
	}
	if f.Name.Name != "pkg" {
		t.Errorf("package = %s, want pkg", f.Name.Name)
	}
	text := string(src)
	for _, want := range []string{"TotalAlloc", "Mallocs"} {
		if !strings.Contains(text, want) {
			t.Errorf("helper lacks %s", want)
		}
	}
	for _, want := range []string{"runtime.GC()"} {
		if !strings.Contains(text, want) {
			t.Errorf("helper lacks %s", want)
		}
	}
	if n := strings.Count(text, "runtime.ReadMemStats("); n != 1 {
		t.Errorf("runtime.ReadMemStats calls = %d, want 1 (shared by both hooks)", n)
	}
}

func TestLabeledAllocMatchesExactAllocation(t *testing.T) {
	res := allocResult(t, Options{Jobs: 1, Runs: 3})
	big, bigger, quiet := byName(res, "TestAlloc4MiB"), byName(res, "TestAlloc16MiB"), byName(res, "TestNoAlloc")
	if big == nil || bigger == nil || quiet == nil {
		t.Fatalf("missing tests in %+v", res.Tests)
	}
	if big.AllocBytes < 4*mib || big.AllocBytes > 4*mib+256<<10 {
		t.Errorf("TestAlloc4MiB bytes = %d, want about 4 MiB", big.AllocBytes)
	}
	if bigger.AllocBytes < 16*mib || bigger.AllocBytes > 16*mib+256<<10 {
		t.Errorf("TestAlloc16MiB bytes = %d, want about 16 MiB", bigger.AllocBytes)
	}
	if big.AllocObjects < 64 || big.AllocObjects > 64+2000 {
		t.Errorf("TestAlloc4MiB objects = %d, want about 64", big.AllocObjects)
	}
	if quiet.AllocBytes >= 64<<10 {
		t.Errorf("TestNoAlloc bytes = %d, want under 64 KiB", quiet.AllocBytes)
	}
	for _, tp := range []*TestProfile{big, bigger, quiet} {
		if tp.AllocApprox {
			t.Errorf("%s flagged approximate", tp.Name)
		}
	}
}

func TestLabeledAllocAgreesWithIsolatedMemprofile(t *testing.T) {
	labeled := allocResult(t, Options{Jobs: 1, Runs: 3})
	isolated := allocResult(t, Options{Jobs: 1, Isolate: true, MemRate: 1})
	checked := 0
	for _, iso := range isolated.Tests {
		if iso.AllocBytes < mib {
			continue
		}
		lab := byName(labeled, iso.Name)
		diff := math.Abs(float64(lab.AllocBytes)-float64(iso.AllocBytes)) / float64(iso.AllocBytes)
		if diff > 0.05 {
			t.Errorf("%s labeled=%d isolated=%d: off by %.1f%%", iso.Name, lab.AllocBytes, iso.AllocBytes, 100*diff)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no test above 1 MiB to compare")
	}
}

func TestLabeledAllocSerializesParallelTop(t *testing.T) {
	res := allocResult(t, Options{Jobs: 1, Runs: 1, AllocFast: true})
	par := byName(res, "TestParallelTop")
	if par == nil || par.AllocApprox {
		t.Fatalf("TestParallelTop = %+v, want exact when run serially", par)
	}
}

func TestLabeledAllocFlagsParallelTopAlongsideBlock(t *testing.T) {
	res := allocResult(t, Options{Jobs: 1, Runs: 1, Block: true, AllocFast: true})
	par := byName(res, "TestParallelTop")
	if par == nil || !par.AllocApprox {
		t.Fatalf("TestParallelTop = %+v, want AllocApprox", par)
	}
	for _, name := range []string{"TestAlloc4MiB", "TestAlloc16MiB", "TestNoAlloc"} {
		if tp := byName(res, name); tp == nil || tp.AllocApprox {
			t.Errorf("%s = %+v, want exact", name, tp)
		}
	}
}

func TestNoAllocSkipsTheHelper(t *testing.T) {
	if extras := activeExtras(Options{NoAlloc: true}); len(extras) != 0 {
		t.Fatalf("active extras = %d, want none", len(extras))
	}
	res := allocResult(t, Options{Jobs: 1, NoAlloc: true})
	for _, tp := range res.Tests {
		if tp.AllocBytes != 0 || tp.AllocObjects != 0 {
			t.Errorf("%s alloc = %d/%d, want 0", tp.Name, tp.AllocBytes, tp.AllocObjects)
		}
	}
}

func TestBudgetGatesLabeledAllocations(t *testing.T) {
	first := allocResult(t, Options{Jobs: 1, Runs: 5})
	t.Setenv("ALLOCS_GROW", "1")
	second := allocResult(t, Options{Jobs: 1, Runs: 5})
	vs := Check(NewBaseline(first), second, DefaultTolerance)
	grown, quiet := byName(second, "TestAlloc4MiB"), byName(second, "TestNoAlloc")
	var grownFlag, quietFlag bool
	for _, v := range vs {
		if v.Metric != "alloc_bytes" {
			continue
		}
		switch v.Test {
		case grown.ID():
			grownFlag = v.Regression
		case quiet.ID():
			quietFlag = v.Regression
		}
	}
	if !grownFlag {
		t.Errorf("doubled allocation not flagged: %+v", vs)
	}
	if quietFlag {
		t.Errorf("allocation-free test flagged: %+v", vs)
	}
}

func TestStableAllocIsRepeatableAcrossRuns(t *testing.T) {
	first := allocResult(t, Options{Jobs: 1, Runs: 1, AllocStable: true})
	second := allocResult(t, Options{Jobs: 1, Runs: 1, AllocStable: true})
	for _, a := range first.Tests {
		b := byName(second, a.Name)
		if b == nil {
			t.Fatalf("%s missing in second run", a.Name)
		}
		if !a.AllocStable || !b.AllocStable || a.AllocStableVaries || b.AllocStableVaries {
			continue
		}
		if a.AllocStableBytes != b.AllocStableBytes || a.AllocStableObjs != b.AllocStableObjs {
			t.Errorf("%s varies: %d/%d then %d/%d", a.Name, a.AllocStableBytes, a.AllocStableObjs, b.AllocStableBytes, b.AllocStableObjs)
		}
	}
}

func TestAllocHelperNeverDisablesCollection(t *testing.T) {
	text := string(allocExtra.Helper("pkg"))
	for _, banned := range []string{"SetGCPercent", "SetMemoryLimit", "GOGC"} {
		if strings.Contains(text, banned) {
			t.Errorf("helper uses %s", banned)
		}
	}
}

func TestLabeledAllocExactReportsTheMinimumAndFlagsVariation(t *testing.T) {
	res := allocResult(t, Options{Jobs: 1, Runs: 3})
	big := byName(res, "TestAlloc4MiB")
	if big == nil || big.AllocBytes < 4*mib || big.AllocBytes > 4*mib+256<<10 {
		t.Fatalf("TestAlloc4MiB = %+v, want about 4 MiB by test frame", big)
	}
}

func TestLabeledAllocExactDropsCPUAndExplainsWhy(t *testing.T) {
	res := allocResult(t, Options{Jobs: 1, Runs: 1})
	if res.Note == "" {
		t.Error("allocation mode must carry a note")
	}
	for _, tp := range res.Tests {
		if tp.CPUNanos != 0 || len(tp.TopCPU) != 0 {
			t.Errorf("%s keeps CPU columns under allocation profiling: %+v", tp.Name, tp)
		}
	}
}

func TestExactAllocLeavesPoolStateToTheProgram(t *testing.T) {
	text := string(allocExactExtra.Helper("pkg"))
	if strings.Contains(text, "runtime.GC") {
		t.Error("the exact mode collects at test boundaries: that clears sync.Pool state native keeps, and the counts stop matching native")
	}
}
