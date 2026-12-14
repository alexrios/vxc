package prof

import (
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func probeFixture(t *testing.T, only string) ProbeResult {
	t.Helper()
	res, err := Probe(t.Context(), ProbeOptions{Options: Options{Root: fixtureRoot(t), Patterns: []string{"."}, Runs: 3}, Only: only})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 {
		t.Fatalf("packages = %d", len(res))
	}
	return res[0]
}

func callsOf(r ProbeResult, suffix string) int64 {
	for _, f := range r.Funcs {
		if strings.HasSuffix(f.Name, suffix) {
			return f.Calls
		}
	}
	return -1
}

func TestProbesCountCallsExactly(t *testing.T) {
	r := probeFixture(t, "")
	for suffix, want := range map[string]int64{".SlowRegexp": 2, ".Fast": 2, ".Helper": 1} {
		if got := callsOf(r, suffix); got != want {
			t.Errorf("%s calls = %d, want %d", suffix, got, want)
		}
	}
	if r.Funcs[0].TotalNS < r.Funcs[len(r.Funcs)-1].TotalNS {
		t.Error("functions not sorted by time")
	}
	if r.BaseMS <= 0 || r.ProbedMS <= 0 {
		t.Errorf("overhead not measured: base=%v probed=%v", r.BaseMS, r.ProbedMS)
	}
}

func TestProbeOnlyFilterLimitsFunctions(t *testing.T) {
	r := probeFixture(t, `Helper$`)
	if len(r.Funcs) != 1 || callsOf(r, ".Helper") != 1 {
		t.Fatalf("funcs = %+v", r.Funcs)
	}
}

func TestProbeRewriteLeavesSourceUntouched(t *testing.T) {
	root := fixtureRoot(t)
	before, err := os.ReadFile(filepath.Join(root, "work.go"))
	if err != nil {
		t.Fatal(err)
	}
	probeFixture(t, "")
	after, _ := os.ReadFile(filepath.Join(root, "work.go"))
	if string(before) != string(after) || strings.Contains(string(after), "vxprof") {
		t.Error("source changed")
	}
	if m, _ := filepath.Glob(filepath.Join(root, "vxprof*")); len(m) != 0 {
		t.Errorf("stray files: %v", m)
	}
}

func TestProbeHooksAnExistingTestMain(t *testing.T) {
	res, err := Probe(t.Context(), ProbeOptions{Options: Options{Root: fixtureRoot(t), Patterns: []string{"./withmain"}, Runs: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if got := callsOf(res[0], ".Double"); got != 5 {
		t.Errorf("Double calls = %d, want 5", got)
	}
}

func TestSmallLeafIsCountedButNotTimed(t *testing.T) {
	r := probeFixture(t, "")
	for _, f := range r.Funcs {
		if strings.HasSuffix(f.Name, ".Twice") && (f.Calls != 1 || f.TotalNS != 0) {
			t.Errorf("Twice = %+v, want 1 call and no timing", f)
		}
	}
	if got := callsOf(r, ".Spin"); got != 1000 {
		t.Errorf("Spin calls = %d, want 1000 with sampled timing", got)
	}
	for _, f := range r.Funcs {
		if strings.HasSuffix(f.Name, ".Spin") && f.TotalNS <= 0 {
			t.Errorf("Spin total = %d, want an estimate above zero", f.TotalNS)
		}
	}
}

func TestExactProbeTimesEveryFunction(t *testing.T) {
	res, err := Probe(t.Context(), ProbeOptions{Options: Options{Root: fixtureRoot(t), Patterns: []string{"."}, Runs: 3}, Exact: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := callsOf(res[0], ".Spin"); got != 1000 {
		t.Errorf("Spin calls = %d, want 1000", got)
	}
}

func TestIsLeafAcceptsGettersAndRejectsCallsAndLoops(t *testing.T) {
	src := `package p
func get(x T) int { return x.n }
func conv(x int) uint8 { return uint8(x) + 1 }
func call(x int) int { return other(x) }
func loop(x int) int { for i := 0; i < x; i++ { x++ }; return x }
func lit() func() { return func() {} }
`
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"get": true, "conv": true, "call": false, "loop": false, "lit": false}
	for _, d := range f.Decls {
		fd := d.(*ast.FuncDecl)
		if got := isLeaf(fd); got != want[fd.Name.Name] {
			t.Errorf("isLeaf(%s) = %v, want %v", fd.Name.Name, got, want[fd.Name.Name])
		}
	}
}

func TestProbeSupportsATestMainThatDoesNotCallRunDirectly(t *testing.T) {
	res, err := Probe(t.Context(), ProbeOptions{Options: Options{Root: fixtureRoot(t), Patterns: []string{"./foreign"}, Runs: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if got := callsOf(res[0], ".Triple"); got != 5 {
		t.Errorf("Triple calls = %d, want 5", got)
	}
}

func TestTinyFuncsAreTheFrequentCheapOnes(t *testing.T) {
	funcs := []FuncProbe{
		{FuncInfo: FuncInfo{Name: "p.cheap"}, Calls: 5_000_000, TotalNS: 50_000_000},
		{FuncInfo: FuncInfo{Name: "p.counted"}, Calls: 5_000_000},
		{FuncInfo: FuncInfo{Name: "p.heavy"}, Calls: 5_000_000, TotalNS: 5_000_000_000},
		{FuncInfo: FuncInfo{Name: "p.rare"}, Calls: 10, TotalNS: 100},
	}
	got := tinyFuncs(funcs)
	if !got["p.cheap"] || !got["p.counted"] || got["p.heavy"] || got["p.rare"] {
		t.Errorf("tiny = %v", got)
	}
}

func TestInstrumentLeavesSkippedFunctionsAlone(t *testing.T) {
	pkgs, err := golist.LoadTags(t.Context(), fixtureRoot(t), "", []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := Instrument(pkgs[0], nil, map[string]bool{pkgs[0].ImportPath + ".Fast": true}, false, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range inst.Funcs {
		if strings.HasSuffix(f.Name, ".Fast") {
			t.Errorf("skipped function was instrumented: %+v", f)
		}
	}
	if len(inst.Funcs) == 0 {
		t.Error("nothing instrumented")
	}
}
