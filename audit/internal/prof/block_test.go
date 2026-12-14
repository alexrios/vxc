package prof

import (
	"strings"
	"testing"
)

func handProfile(names ...string) *Profile {
	p := &Profile{SampleTypes: []ValueType{{Type: "contentions", Unit: "count"}, {Type: "delay", Unit: "nanoseconds"}}}
	for i, n := range names {
		id := uint64(i + 1)
		p.Functions = append(p.Functions, &Function{ID: id, Name: n})
		p.Locations = append(p.Locations, &Location{ID: id, Lines: []Line{{FuncID: id}}})
	}
	return p
}

func ownerTests(names ...string) map[string]*TestProfile {
	m := make(map[string]*TestProfile, len(names))
	for _, n := range names {
		m[n] = &TestProfile{Name: n}
	}
	return m
}

func TestBlockOwnerUsesLabelFirst(t *testing.T) {
	p := handProfile("github.com/x/p.TestB")
	s := Sample{LocationIDs: []uint64{1}, Labels: []Label{{Key: labelKey, Str: "TestA"}}}
	if got := blockOwner(p, s, ownerTests("TestA", "TestB")); got != "TestA" {
		t.Fatalf("owner = %q, want TestA", got)
	}
}

func TestBlockOwnerMatchesTopLevelAndSubtestFrames(t *testing.T) {
	tests := ownerTests("TestA")
	for _, name := range []string{"github.com/x/p.TestA", "github.com/x/p.TestA.func1", "github.com/x/p.TestA.func1.2", "github.com/x/p.TestA-range1", "github.com/x/p.TestA.func1-range2"} {
		p := handProfile(name)
		if got := blockOwner(p, Sample{LocationIDs: []uint64{1}}, tests); got != "TestA" {
			t.Errorf("%s owner = %q, want TestA", name, got)
		}
	}
	for _, name := range []string{"github.com/x/p.(*Suite).TestA", "github.com/x/p.helper"} {
		p := handProfile(name)
		if got := blockOwner(p, Sample{LocationIDs: []uint64{1}}, tests); got != "" {
			t.Errorf("%s owner = %q, want none", name, got)
		}
	}
}

func TestBlockOwnerPicksOutermostTestFrame(t *testing.T) {
	p := handProfile("github.com/x/p.TestB", "github.com/x/p.TestA")
	s := Sample{LocationIDs: []uint64{1, 2}}
	if got := blockOwner(p, s, ownerTests("TestA", "TestB")); got != "TestA" {
		t.Fatalf("owner = %q, want TestA", got)
	}
}

func TestBlockOwnerIgnoresUnknownTestNames(t *testing.T) {
	p := handProfile("github.com/x/p.TestZ")
	if got := blockOwner(p, Sample{LocationIDs: []uint64{1}}, ownerTests("TestA")); got != "" {
		t.Fatalf("owner = %q, want none", got)
	}
}

func TestBlockAttributionConservesTotal(t *testing.T) {
	p := handProfile("github.com/x/p.TestA", "github.com/x/p.TestB", "github.com/x/p.helper")
	p.Samples = []Sample{
		{LocationIDs: []uint64{1}, Values: []int64{1, 10}},
		{LocationIDs: []uint64{1}, Values: []int64{1, 20}},
		{LocationIDs: []uint64{2}, Values: []int64{1, 30}},
		{LocationIDs: []uint64{3}, Values: []int64{1, 40}},
	}
	owned, rest, _, _ := splitBlock(p, ownerTests("TestA", "TestB"))
	col := p.TypeIndex("delay")
	a, b := owned["TestA"].Total(col), owned["TestB"].Total(col)
	r := rest.Total(col)
	if a != 30 || b != 30 || r != 40 {
		t.Fatalf("TestA=%d TestB=%d rest=%d, want 30 30 40", a, b, r)
	}
	if a+b+r != p.Total(col) {
		t.Fatalf("split sums to %d, want %d", a+b+r, p.Total(col))
	}
}

func TestBlockAttributionSumsToTheWholeProfile(t *testing.T) {
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./blocky"}, Jobs: 1, Block: true, Mutex: true})
	if err != nil {
		t.Fatal(err)
	}
	wait, quiet := byName(res, "TestWaitsOnChannel"), byName(res, "TestQuiet")
	if wait == nil || quiet == nil {
		t.Fatal("missing TestWaitsOnChannel or TestQuiet")
	}
	if wait.BlockNanos < 30e6 {
		t.Errorf("TestWaitsOnChannel block_ns = %d, want >= 30ms", wait.BlockNanos)
	}
	if quiet.BlockNanos >= 5e6 {
		t.Errorf("TestQuiet block_ns = %d, want < 5ms", quiet.BlockNanos)
	}
	if wait.BlockNanos <= quiet.BlockNanos {
		t.Errorf("TestWaitsOnChannel %d not above TestQuiet %d", wait.BlockNanos, quiet.BlockNanos)
	}
	var sum int64
	for _, tp := range res.Tests {
		sum += tp.BlockNanos
		for _, s := range tp.TopBlock {
			if s.Flat < 0 || s.Cum < s.Flat {
				t.Errorf("%s top_block %+v: want flat >= 0 and cum >= flat", tp.Name, s)
			}
		}
	}
	if sum < 30e6 || sum > 10e9 {
		t.Errorf("sum of block_ns = %d, want within [30ms, 10s]", sum)
	}
}

func TestBlockOffByDefault(t *testing.T) {
	res, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./blocky"}, Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range res.Tests {
		if tp.BlockNanos != 0 || tp.MutexNanos != 0 || len(tp.TopBlock) != 0 || len(tp.TopMutex) != 0 {
			t.Errorf("%s block/mutex fields set without -block or -mutex: %+v", tp.Name, tp)
		}
	}
}

func TestPrettyBlockPrintsNothingWhenZero(t *testing.T) {
	var b strings.Builder
	prettyBlock(&b, &TestProfile{Name: "TestA"})
	if b.Len() != 0 {
		t.Fatalf("pretty output = %q, want empty", b.String())
	}
}

func TestPrettyBlockPrintsBlockAndMutexLines(t *testing.T) {
	var b strings.Builder
	tp := &TestProfile{
		BlockNanos: 40e6,
		TopBlock:   []FuncStat{{Name: "lab.Wait", Flat: 30e6, Cum: 40e6}},
		MutexNanos: 5e6,
		TopMutex:   []FuncStat{{Name: "lab.Lock", Flat: 5e6, Cum: 5e6}},
	}
	prettyBlock(&b, tp)
	want := "  block      40.0ms\n" +
		"  block flat     30.0ms cum     40.0ms  lab.Wait\n" +
		"  mutex       5.0ms\n" +
		"  mutex flat      5.0ms cum      5.0ms  lab.Lock\n"
	if b.String() != want {
		t.Fatalf("pretty = %q, want %q", b.String(), want)
	}
}

func TestAIBlockLines(t *testing.T) {
	var b strings.Builder
	tp := &TestProfile{
		Package:  "p",
		Name:     "TestA",
		TopBlock: []FuncStat{{Name: "lab.Wait", Flat: 30e6, Cum: 40e6}},
		TopMutex: []FuncStat{{Name: "lab.Lock", Flat: 5e6, Cum: 5e6}},
	}
	aiBlock(&b, tp)
	want := "k=block t=p.TestA fn=lab.Wait flat=30.0 cum=40.0\n" +
		"k=mutex t=p.TestA fn=lab.Lock flat=5.0 cum=5.0\n"
	if b.String() != want {
		t.Fatalf("ai = %q, want %q", b.String(), want)
	}
}

func TestBlockSplitSeparatesBackgroundIdleFromShared(t *testing.T) {
	p := handProfile("runtime.chanrecv1", "testing.runTests.func1", "github.com/x/p.TestA", "runtime.selectgo", "sync.(*Mutex).Unlock", "p.init")
	p.Samples = []Sample{
		{LocationIDs: []uint64{1, 2}, Values: []int64{1, 900}},
		{LocationIDs: []uint64{1, 3}, Values: []int64{1, 50}},
		{LocationIDs: []uint64{4}, Values: []int64{1, 30}},
		{LocationIDs: []uint64{5, 6}, Values: []int64{1, 7}},
	}
	owned, shared, idle, _ := splitBlock(p, ownerTests("TestA"))
	if got := owned["TestA"].Total(1); got != 50 {
		t.Errorf("TestA delay = %d, want 50", got)
	}
	if got := idle.Total(1); got != 930 {
		t.Errorf("idle delay = %d, want 930 (framework wait and idle selectgo)", got)
	}
	if got := shared.Total(1); got != 7 {
		t.Errorf("shared delay = %d, want 7", got)
	}
	if owned["TestA"].Total(1)+idle.Total(1)+shared.Total(1) != 987 {
		t.Error("the three buckets must sum to the profile total")
	}
}

func TestBlockSplitPutsRuntimeInternalContentionInItsOwnBucket(t *testing.T) {
	p := handProfile("runtime.unlock", "runtime.gcBgMarkWorker", "sync.(*Mutex).Unlock", "p.init", "github.com/x/p.TestA")
	p.Samples = []Sample{
		{LocationIDs: []uint64{1, 2}, Values: []int64{1, 40}},
		{LocationIDs: []uint64{3, 4}, Values: []int64{1, 9}},
		{LocationIDs: []uint64{3, 5}, Values: []int64{1, 11}},
	}
	owned, shared, idle, rt := splitBlock(p, ownerTests("TestA"))
	if got := rt.Total(1); got != 40 {
		t.Errorf("runtime delay = %d, want 40", got)
	}
	if got := shared.Total(1); got != 9 {
		t.Errorf("shared delay = %d, want 9", got)
	}
	if got := owned["TestA"].Total(1); got != 11 {
		t.Errorf("TestA delay = %d, want 11", got)
	}
	if owned["TestA"].Total(1)+idle.Total(1)+shared.Total(1)+rt.Total(1) != 60 {
		t.Error("the four buckets must sum to the profile total")
	}
}
