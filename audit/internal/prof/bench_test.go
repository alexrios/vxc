package prof

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/stats"
)

func TestParseBenchOutputStandardLines(t *testing.T) {
	out := strings.Join([]string{
		"goos: linux",
		"BenchmarkA-8   \t 1000\t      1200 ns/op\t      64 B/op\t       2 allocs/op",
		"BenchmarkB/sub-8\t  500\t       300 ns/op",
		"BenchmarkA-8   \t 1000\t      1300 ns/op\t      64 B/op\t       2 allocs/op",
		"BenchmarkB/sub-8\t  500\t       310 ns/op\t       8 B/op\t       1 allocs/op",
		"BenchmarkA-8   \t 1000\t      1250 ns/op\t      64 B/op\t       2 allocs/op",
		"PASS",
		"ok  \texample\t1.2s",
	}, "\n")
	rs := parseBenchOutput("example/pkg", out, 8)
	if len(rs) != 2 || rs[0].Name != "BenchmarkA" || rs[1].Name != "BenchmarkB/sub" {
		t.Fatalf("names and order: %+v", rs)
	}
	a, b := rs[0], rs[1]
	if a.Package != "example/pkg" || !slices.Equal(a.NsOp, []float64{1200, 1300, 1250}) {
		t.Errorf("BenchmarkA ns: %+v", a)
	}
	if len(a.BytesOp) != 3 || len(a.AllocsOp) != 3 || a.AllocsOp[0] != 2 {
		t.Errorf("BenchmarkA bytes and allocs: %+v", a)
	}
	if !slices.Equal(b.NsOp, []float64{300, 310}) {
		t.Errorf("BenchmarkB ns: %+v", b)
	}
	if !slices.Equal(b.BytesOp, []float64{8}) || !slices.Equal(b.AllocsOp, []float64{1}) {
		t.Errorf("BenchmarkB bytes and allocs must be shorter than ns: %+v", b)
	}
}

func TestParseBenchOutputIgnoresNoise(t *testing.T) {
	out := strings.Join([]string{
		"goos: linux",
		"goarch: amd64",
		"pkg: example",
		"cpu: Some CPU @ 3GHz",
		"--- FAIL: BenchmarkC",
		"BenchmarkD-8   \t 10\t abc ns/op",
		"BenchmarkE-8   \t 10\t 5 ns/op",
		"PASS",
		"ok  \texample\t0.1s",
	}, "\n")
	rs := parseBenchOutput("example", out, 8)
	if len(rs) != 1 || rs[0].Name != "BenchmarkE" || !slices.Equal(rs[0].NsOp, []float64{5}) {
		t.Errorf("only BenchmarkE is a result: %+v", rs)
	}
}

func TestParseBenchOutputStripsOnlyTheProcsSuffix(t *testing.T) {
	out := "BenchmarkX-1abc\t10\t5 ns/op\nBenchmarkX/size-100-8\t10\t5 ns/op\n"
	rs := parseBenchOutput("p", out, 8)
	if len(rs) != 2 || rs[0].Name != "BenchmarkX-1abc" || rs[1].Name != "BenchmarkX/size-100" {
		t.Errorf("names: %+v", rs)
	}
}

func TestParseBenchOutputKeepsNumericTailsWithoutProcsSuffix(t *testing.T) {
	out := "BenchmarkX/size-100\t10\t5 ns/op\nBenchmarkY-1\t10\t5 ns/op\n"
	rs := parseBenchOutput("p", out, 1)
	if len(rs) != 2 || rs[0].Name != "BenchmarkX/size-100" || rs[1].Name != "BenchmarkY-1" {
		t.Errorf("names under GOMAXPROCS=1: %+v", rs)
	}
}

func TestBuildTestsBuildsEveryBinaryInOneCommand(t *testing.T) {
	pkgs, err := golist.LoadTags(t.Context(), fixtureRoot(t), "", []string{"./benchy", "./lab"})
	if err != nil || len(pkgs) != 2 {
		t.Fatalf("packages = %d, err = %v", len(pkgs), err)
	}
	dir := t.TempDir()
	o := BenchOptions{Root: fixtureRoot(t)}
	bins, err := buildBenchBinaries(t.Context(), o, pkgs, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		if _, err := os.Stat(bins[p.ImportPath]); err != nil {
			t.Errorf("%s: %v", p.ImportPath, err)
		}
	}
}

func TestRunBenchmarksOnFixture(t *testing.T) {
	rs, err := RunBenchmarks(t.Context(), BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy"}, Count: 6, BenchTime: "20ms"})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]BenchResult{}
	for _, r := range rs {
		byName[r.Name] = r
	}
	fast, okFast := byName["BenchmarkFast"]
	allocs, okAllocs := byName["BenchmarkAllocs"]
	if !okFast || !okAllocs {
		t.Fatalf("benchmarks found: %+v", rs)
	}
	if len(fast.NsOp) != 6 || len(allocs.NsOp) != 6 {
		t.Errorf("samples: fast=%d allocs=%d, want 6", len(fast.NsOp), len(allocs.NsOp))
	}
	if stats.Median(allocs.AllocsOp) != 1 || stats.Median(allocs.BytesOp) != 1024 {
		t.Errorf("allocs %v bytes %v, want 1 and 1024", allocs.AllocsOp, allocs.BytesOp)
	}
	if stats.Median(fast.AllocsOp) != 0 {
		t.Errorf("fast allocs %v, want 0", fast.AllocsOp)
	}
}

func TestRunBenchmarksFailingBenchmarkIsAnError(t *testing.T) {
	_, err := RunBenchmarks(t.Context(), BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy/failing"}, Count: 1, BenchTime: "1ms"})
	if err == nil || !strings.Contains(err.Error(), "benchy/failing") {
		t.Errorf("want an error naming the package, got %v", err)
	}
}

func TestRunBenchmarksKeepGoingSkipsFailure(t *testing.T) {
	rs, err := RunBenchmarks(t.Context(), BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy/failing"}, Count: 2, BenchTime: "5ms", KeepGoing: true})
	if err != nil || len(rs) != 0 {
		t.Fatalf("results = %v, err = %v, want none and no error", rs, err)
	}
}

func TestRunBenchmarksProcessesMultiplyTheSamples(t *testing.T) {
	rs, err := RunBenchmarks(t.Context(), BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy"}, Count: 2, Processes: 3, BenchTime: "5ms"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if len(r.NsOp) != 6 {
			t.Errorf("%s samples = %d, want 6 (3 processes x count 2)", r.Name, len(r.NsOp))
		}
	}
}

func TestRunBenchmarksKeepsTheBuildDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bins")
	o := BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy"}, Count: 1, BenchTime: "1ms", BuildDir: dir}
	if _, err := RunBenchmarks(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "all", "benchy.test")); err != nil {
		t.Errorf("build dir not kept: %v", err)
	}
}

func TestRunBenchmarksBuildsPackagesWithTheSameName(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := t.TempDir()
	files := map[string]string{
		"go.mod":              "module dup\n\ngo 1.22\n",
		"a/util/util.go":      "package util\n\nfunc X() int { return 1 }\n",
		"a/util/util_test.go": "package util\n\nimport \"testing\"\n\nfunc BenchmarkX(b *testing.B) {\n\tfor range b.N {\n\t\tX()\n\t}\n}\n",
		"b/util/util.go":      "package util\n\nfunc Y() int { return 2 }\n",
		"b/util/util_test.go": "package util\n\nimport \"testing\"\n\nfunc BenchmarkY(b *testing.B) {\n\tfor range b.N {\n\t\tY()\n\t}\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := RunBenchmarks(t.Context(), BenchOptions{Root: root, Patterns: []string{"./..."}, Count: 1, BenchTime: "1ms", BuildDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	pkgs := map[string]bool{}
	for _, r := range rs {
		pkgs[r.Package] = true
	}
	if len(pkgs) != 2 {
		t.Errorf("packages with results = %v, want both util packages", pkgs)
	}
}

func TestRunBenchmarksConcurrentRunsShareTheBuildDir(t *testing.T) {
	o := BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy"}, Count: 1, BenchTime: "1ms", BuildDir: t.TempDir()}
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := RunBenchmarks(t.Context(), o)
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestLockBuildDirTakesOverStaleLockOfDeadProcess(t *testing.T) {
	dir := t.TempDir()
	dead := exec.Command(os.Args[0], "-test.run=^$")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "build.lock")
	if err := os.WriteFile(path, []byte(strconv.Itoa(dead.Process.Pid)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	unlock, err := lockBuildDir(ctx, time.Hour, dir)
	if err != nil {
		t.Fatalf("lock of a dead process not taken over: %v", err)
	}
	unlock()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lock not released: %v", err)
	}
}

func TestLockBuildDirTakesOverIdleLockAfterTimeout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "build.lock")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockBuildDir(t.Context(), 3*benchLockPoll, dir)
	if err != nil {
		t.Fatalf("idle lock not taken over: %v", err)
	}
	unlock()
}

func TestLockBuildDirWaitsForALiveHolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "build.lock")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*benchLockPoll)
	defer cancel()
	if _, err := lockBuildDir(ctx, time.Hour, dir); err == nil {
		t.Fatal("a live holder must not be taken over before the timeout")
	}
}

func TestRunPairedBenchmarksPairsEveryBenchmarkOfTheFixture(t *testing.T) {
	o := BenchOptions{Root: fixtureRoot(t), Patterns: []string{"./benchy"}, Count: 2, Processes: 2, BenchTime: "1ms", BuildDir: t.TempDir(), Against: "HEAD"}
	pairs, head, err := RunPairedBenchmarks(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) == 0 || len(pairs) != len(head) {
		t.Fatalf("pairs = %d, head results = %d", len(pairs), len(head))
	}
	for _, p := range pairs {
		if len(p.BaseNs) != 4 || len(p.HeadNs) != 4 {
			t.Errorf("%s: samples base=%d head=%d, want 4 each (count 2 x processes 2)", p.ID, len(p.BaseNs), len(p.HeadNs))
		}
	}
}

func TestCollectPairsMapsEachSideToItsBinary(t *testing.T) {
	headPkgs := []golist.Package{{ImportPath: "ex/p", Dir: "head"}}
	basePkgs := []golist.Package{{ImportPath: "ex/p", Dir: "base"}}
	var calls []string
	list := func(context.Context, golist.Package) ([]string, error) { return []string{"BenchmarkA"}, nil }
	run := func(_ context.Context, isHead bool, pkg golist.Package, name string) ([]BenchResult, error) {
		side, ns, allocs := "base", 100.0, 1.0
		if isHead {
			side, ns, allocs = "head", 300.0, 2.0
		}
		calls = append(calls, side+":"+pkg.Dir)
		return []BenchResult{{Package: pkg.ImportPath, Name: name, NsOp: []float64{ns}, AllocsOp: []float64{allocs}}}, nil
	}
	pairs, head, err := collectPairs(t.Context(), BenchOptions{Bench: ".", Processes: 2, Count: 1}, headPkgs, basePkgs, list, run)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"base:base", "head:head", "base:base", "head:head"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %v, want interleaved %v", calls, want)
	}
	if len(pairs) != 1 || len(head) != 1 {
		t.Fatalf("pairs = %+v, head = %+v", pairs, head)
	}
	p := pairs[0]
	if p.ID != "ex/p.BenchmarkA" || !slices.Equal(p.BaseNs, []float64{100, 100}) || !slices.Equal(p.HeadNs, []float64{300, 300}) {
		t.Errorf("base side must hold the base samples: %+v", p)
	}
	if !slices.Equal(p.BaseAllocs, []float64{1, 1}) || !slices.Equal(p.HeadAllocs, []float64{2, 2}) {
		t.Errorf("allocs mapped to the wrong side: %+v", p)
	}
	if p.Block != 1 {
		t.Errorf("Block = %d, want the samples of one process (1)", p.Block)
	}
}

func TestBenchBinariesAreLinkedWithoutDebugInfo(t *testing.T) {
	got := testFlags("integration", "off")
	want := []string{"-ldflags=-w", "-tags", "integration", "-pgo=off"}
	if !slices.Equal(got, want) {
		t.Errorf("testFlags = %v, want %v: the linker drops DWARF as go test does, cutting its peak memory by a quarter", got, want)
	}
}
