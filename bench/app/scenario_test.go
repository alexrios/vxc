package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/bench/measure"
)

func TestWorkIgnoresTheCorpusPathAndTheLineOrder(t *testing.T) {
	a := workOf([]byte("/c/b.go:1: x\n/c/a.go:2: y\n"), "/c", 1)
	b := workOf([]byte("a.go:2: y\nb.go:1: x\n"), "/elsewhere", 1)
	if a != b || a.OutputLines != 2 || a.Exit != 1 {
		t.Fatalf("a = %+v, b = %+v", a, b)
	}
	if workOf(nil, "/c", 0).OutputLines != 0 {
		t.Fatal("empty output counted as a line")
	}
}

func TestDriftComparesWorkAlwaysAndInstructionsOnlyForTheSameBinary(t *testing.T) {
	instr := func(v float64) *float64 { return &v }
	w := measure.Work{Exit: 1, OutputLines: 3, OutputSHA256: "h"}
	rec := measure.Record{ID: "r", Row: measure.Row{BinarySHA256: "b1", CorpusTree: "t", Instructions: instr(1000), Work: &w}}
	got := measure.Row{BinarySHA256: "b1", CorpusTree: "t", Instructions: instr(1005), Work: &w}
	if d := drift(rec, got, Scenario{}, false); len(d) != 0 {
		t.Fatalf("0.5%% drift flagged: %v", d)
	}
	got.Instructions = instr(1020)
	if d := drift(rec, got, Scenario{}, false); len(d) != 1 || !strings.Contains(d[0], "instructions") {
		t.Fatalf("2%% drift not flagged: %v", d)
	}
	if d := drift(rec, got, Scenario{}, true); len(d) != 0 {
		t.Fatalf("work-only compared instructions: %v", d)
	}
	other := measure.Work{Exit: 1, OutputLines: 4, OutputSHA256: "g"}
	got.Work, got.BinarySHA256 = &other, "b2"
	if d := drift(rec, got, Scenario{}, false); len(d) != 2 || !strings.Contains(d[1], "not the same version") {
		t.Fatalf("got %v", d)
	}
}

func TestScenarioFileNeedsPinnedCorporaAndUniqueIDs(t *testing.T) {
	root := t.TempDir()
	write := func(body string) {
		path := filepath.Join(root, scenarioFile)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"corpora":{"c":{"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},"scenarios":[{"id":"a","corpus":"c","mode":"warm","memory_max":"1G","argv":["x"],"runs":1,"cpus":"1","cache":{"result":"none"},"reset":["r"]},{"id":"a","corpus":"c","mode":"warm","memory_max":"1G","argv":["x"],"runs":1,"cpus":"1","cache":{"result":"none"},"reset":["r"]}]}`)
	if _, err := loadScenarios(root); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("duplicate id: %v", err)
	}
	write(`{"corpora":{},"scenarios":[{"id":"a","corpus":"c","mode":"warm","memory_max":"1G","argv":["x"],"runs":1,"cpus":"1","cache":{"result":"none"},"reset":["r"]}]}`)
	if _, err := loadScenarios(root); err == nil || !strings.Contains(err.Error(), "no pinned commit") {
		t.Fatalf("unpinned corpus: %v", err)
	}
}

func TestVerifyPicksTheLatestRecordOfEachScenario(t *testing.T) {
	all := Scenarios{Scenarios: []Scenario{{ID: "a", Tags: []string{"fast"}}, {ID: "b"}}}
	recs := []measure.Record{
		{ID: "1", Row: measure.Row{V: 2, Scenario: "a", VxlintCommit: "aaaaaaa1"}},
		{ID: "2", Row: measure.Row{V: 2, Scenario: "a", VxlintCommit: "bbbbbbb2"}},
		{ID: "3", Row: measure.Row{V: 2, Scenario: "b", VxlintCommit: "aaaaaaa1"}},
		{ID: "4", Row: measure.Row{Scenario: "a"}},
	}
	ids := func(rs []measure.Record) string {
		var out []string
		for _, r := range rs {
			out = append(out, r.ID)
		}
		return strings.Join(out, ",")
	}
	if got := ids(verifyTargets(recs, nil, []string{"fast"}, all)); got != "2" {
		t.Fatalf("by tag: %s", got)
	}
	if got := ids(verifyTargets(recs, []string{"aaaaaaa"}, nil, all)); got != "1,3" {
		t.Fatalf("by commit: %s", got)
	}
}

func TestCacheStateIsEnforcedPerSideAndAcrossAPair(t *testing.T) {
	peer := Scenario{ID: "p", Corpus: "c", Mode: "warm", Argv: []string{"golangci-lint"}, Cache: CacheState{Result: "none", Build: "warm"}, Reset: []string{"{cache}/lint"}, Prime: []string{"golangci-lint"}}
	ours := Scenario{ID: "v", Corpus: "c", Mode: "warm", Argv: []string{"{vxc}", "lint", "-no-cache"}, Build: map[string]string{"{vxc}": "./cmd/vxc"}, Cache: CacheState{Result: "none"}, Baseline: "p"}
	all := []Scenario{peer, ours}
	if err := checkCache(ours, all); err != nil {
		t.Fatalf("equal work rejected: %v", err)
	}
	cached := ours
	cached.Argv = []string{"{vxc}", "lint"}
	if err := checkCache(cached, all); err == nil || !strings.Contains(err.Error(), "-no-cache") {
		t.Fatalf("vxc without -no-cache accepted: %v", err)
	}
	cached.Cache, cached.Prime = CacheState{Result: "warm"}, []string{"{vxc}", "lint"}
	if err := checkCache(cached, all); err == nil || !strings.Contains(err.Error(), "not equal work") {
		t.Fatalf("cached side against an uncached baseline accepted: %v", err)
	}
	coldBuild := ours
	coldBuild.Cache, coldBuild.Reset = CacheState{Result: "none", Build: "cold"}, []string{"{gocache}"}
	if err := checkCache(coldBuild, all); err == nil || !strings.Contains(err.Error(), "not equal work") {
		t.Fatalf("cold build cache against a warm-build baseline accepted: %v", err)
	}
	unreset := peer
	unreset.Reset = nil
	if err := checkCache(unreset, all); err == nil || !strings.Contains(err.Error(), "reset") {
		t.Fatalf("peer result cache never deleted accepted: %v", err)
	}
}

func TestTestRunnerWorkIsTheResultSetWithoutTimings(t *testing.T) {
	spec := OutputSpec{Format: formatTestJSON}
	a := spec.work([]byte(`{"Action":"pass","Package":"p","Test":"T","Elapsed":0.1}`+"\n"+`{"Action":"output","Package":"p","Output":"x"}`+"\n"+`{"Action":"pass","Package":"p","Elapsed":0.4}`+"\n"), "/c", 0)
	b := spec.work([]byte(`{"Action":"pass","Package":"p","Elapsed":9}`+"\n"+`{"Action":"pass","Package":"p","Test":"T","Elapsed":7}`+"\n"), "/d", 0)
	if a != b || a.OutputLines != 2 {
		t.Fatalf("a = %+v, b = %+v", a, b)
	}
	if c := spec.work([]byte(`{"Action":"fail","Package":"p","Test":"T"}`+"\n"), "/c", 1); c.OutputSHA256 == a.OutputSHA256 {
		t.Fatal("a failing test hashed like a passing one")
	}
}

func TestOutputKeepAndExtractReduceFindingsToTheSharedSubset(t *testing.T) {
	spec := OutputSpec{Keep: "should have comment", Extract: `^(.*?:\d+)(?::\d+)?: `}
	a := spec.work([]byte("/c/a.go:3:1: exported func F should have comment or be unexported\n/c/a.go:9:1: stutters\n"), "/c", 1)
	b := spec.work([]byte("a.go:3: exported func F should have comment or be unexported\n"), "/c", 1)
	if a != b || a.OutputLines != 1 {
		t.Fatalf("a = %+v, b = %+v", a, b)
	}
}

func TestACountedGoTestPeerNeedsNoResetAndASnapshotNeedsAPrime(t *testing.T) {
	peer := Scenario{ID: "p", Corpus: "c", Mode: "warm", Argv: []string{"go", "test", "-count=1"}, Cache: CacheState{Result: "none"}}
	if err := checkCache(peer, []Scenario{peer}); err != nil {
		t.Fatalf("go test -count=1 rejected: %v", err)
	}
	snap := Scenario{ID: "s", Corpus: "c", Mode: "warm", Argv: []string{"go", "test"}, Cache: CacheState{Result: "warm"}, Prime: []string{"go", "test"}, Snapshot: []string{"{cache}/go"}}
	if err := checkCache(snap, []Scenario{snap}); err != nil {
		t.Fatalf("primed snapshot rejected: %v", err)
	}
	snap.Prime = nil
	if err := checkCache(snap, []Scenario{snap}); err == nil {
		t.Fatal("snapshot without a prime accepted")
	}
}

func TestSubsetEqualityNeedsIdenticalOutcomesAndNoMissedFailingPackage(t *testing.T) {
	full := []string{"a\t\tpass", "a\tT\tpass", "b\t\tfail", "b\tU\tfail", "c\t\tpass"}
	ok := subsetOf([]string{"a\t\tpass", "a\tT\tpass", "b\t\tfail", "b\tU\tfail"}, full, "g")
	if !ok.Subset || ok.Missed != 0 || ok.Ran != 4 {
		t.Fatalf("a faithful subset: %+v", ok)
	}
	flipped := subsetOf([]string{"a\tT\tfail"}, full, "g")
	if flipped.Subset || flipped.Mismatched != 1 {
		t.Fatalf("a changed outcome: %+v", flipped)
	}
	missed := subsetOf([]string{"a\t\tpass", "a\tT\tpass"}, full, "g")
	if missed.Missed != 1 || missed.MissedPackages[0] != "b" {
		t.Fatalf("a missed failing package: %+v", missed)
	}
}

func TestLinkTreeCreatesTheParentOfTheDestination(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "seed", "go")
	if err := os.MkdirAll(from, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(root, "scenario", "go")
	if err := linkTree(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(to, "f")); err != nil {
		t.Fatalf("file not linked: %v", err)
	}
}

func TestScenarioFieldsAreRejectedBeforeAnythingRuns(t *testing.T) {
	pin := Corpus{Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
	ok := Scenario{ID: "s", Mode: "warm", CPUs: "4-7", Memory: "6G"}
	if err := checkFields(ok, pin); err != nil {
		t.Fatalf("a valid scenario rejected: %v", err)
	}
	for name, bad := range map[string]Scenario{
		"mode":   {ID: "s", Mode: "selection", CPUs: "4-7", Memory: "6G"},
		"cpus":   {ID: "s", Mode: "warm", CPUs: "all", Memory: "6G"},
		"memory": {ID: "s", Mode: "warm", CPUs: "4"},
	} {
		if err := checkFields(bad, pin); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := checkFields(ok, Corpus{Commit: "abc"}); err == nil {
		t.Fatal("a short corpus commit accepted")
	}
}

func TestAProfileReplacesTheScenarioCoresAndMemoryAndMustBeDeclared(t *testing.T) {
	profiles := map[string]Profile{"gh-private": {CPUs: "4,5", Memory: "7G", VCPUs: 2}}
	sc := Scenario{ID: "s", CPUs: "4-7", Memory: "6G", Profile: "gh-private"}
	if err := applyProfile(&sc, profiles); err != nil || sc.CPUs != "4,5" || sc.Memory != "7G" {
		t.Fatalf("%+v: %v", sc, err)
	}
	if err := applyProfile(&Scenario{ID: "s", Profile: "gh-huge"}, profiles); err == nil {
		t.Fatal("an undeclared profile accepted")
	}
	if err := applyProfile(&Scenario{ID: "s", Profile: "gh-private"}, map[string]Profile{"gh-private": {CPUs: "4-7", Memory: "7G", VCPUs: 2}}); err == nil {
		t.Fatal("a profile whose vcpus differ from its cores accepted")
	}
}

func TestSourceTreesNameEveryModuleOfTheCheckout(t *testing.T) {
	trees := sourceTrees("../..")
	for _, path := range []string{"cmd/vxc", "lint", "fmt", "test", "kit", "parser", "go.work"} {
		if len(trees[path]) != 40 {
			t.Errorf("source tree of %s = %q, want a 40-digit git hash", path, trees[path])
		}
	}
}

func TestWorkOnlyRunsIgnoreThePinningOfTheMachineThatMeasures(t *testing.T) {
	sc := Scenario{CPUs: "4094", ASLROff: true}
	cmd := measure.Command{Argv: []string{"true"}}
	suite := measure.Suite{Dir: t.TempDir(), Memory: "3G"}
	_, w, _, _, err := oneRun(suite, cmd, sc, suite.Dir, true)
	if err != nil || w.Exit != 0 || w.OutputLines != 0 {
		t.Fatalf("a work-only run was pinned to cpu 4094: %+v, %v", w, err)
	}
}
