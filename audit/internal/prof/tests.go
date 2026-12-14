package prof

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const (
	defaultMemRate = 4096
	defaultTopN    = 10
)

const exactTimeoutScale = 6

const allocNote = "allocations attributed by test frame under a rate-1 heap profile; cpu columns omitted and wall measured under allocation profiling, not comparable with a run without it"

// Options selects what to profile and how.
type Options struct {
	Root            string
	Patterns        []string
	Tags            string
	Run             string
	Jobs            int
	Repeat          int
	Runs            int
	MemRate         int
	NoAlloc         bool
	AllocStable     bool
	AllocNativeAll  bool
	AllocNativeReps int
	AllocTestBudget time.Duration
	AllocFast       bool
	Isolate         bool
	Block           bool
	Mutex           bool
	Timeout         time.Duration
	TopN            int
}

func (o Options) withDefaults() Options {
	if o.Jobs <= 0 {
		o.Jobs = max(1, runtime.NumCPU())
		if o.Isolate {
			o.Jobs = max(1, runtime.NumCPU()/2)
		}
	}
	if o.Timeout <= 0 {
		o.Timeout = nativeTimeout
		if allocExactOn(o) {
			o.Timeout *= exactTimeoutScale
		}
	}
	if o.AllocTestBudget == 0 {
		o.AllocTestBudget = defaultRate1Budget
	}
	o.Repeat = max(o.Repeat, 1)
	o.Runs = max(o.Runs, 1)
	if o.MemRate <= 0 {
		o.MemRate = defaultMemRate
	}
	if o.TopN <= 0 {
		o.TopN = defaultTopN
	}
	if len(o.Patterns) == 0 {
		o.Patterns = []string{"./..."}
	}
	return o
}

// TestProfile is the cost of one test: wall time per run, CPU and allocation totals and the top functions.
type TestProfile struct {
	Package    string     `json:"package"`
	Name       string     `json:"name"`
	Passed     bool       `json:"passed"`
	WallMS     []float64  `json:"wall_ms"`
	CPUNanos   int64      `json:"cpu_ns"`
	AllocBytes int64      `json:"alloc_bytes"`
	TopCPU     []FuncStat `json:"top_cpu"`
	TopAlloc   []FuncStat `json:"top_alloc"`
	Output     string     `json:"output,omitempty"`

	AllocObjects        int64          `json:"alloc_objects,omitempty"`
	AllocApprox         bool           `json:"alloc_approx,omitempty"`
	AllocGCs            int64          `json:"alloc_gcs,omitempty"`
	AllocVaries         bool           `json:"alloc_varies,omitempty"`
	Variable            bool           `json:"variable,omitempty"`
	AllocStable         bool           `json:"-"`
	AllocStableBytes    int64          `json:"alloc_stable_bytes,omitempty"`
	AllocStableObjs     int64          `json:"alloc_stable_objects,omitempty"`
	AllocStableSamples  int            `json:"alloc_stable_samples,omitempty"`
	AllocStableBytesMax int64          `json:"alloc_stable_bytes_max,omitempty"`
	AllocStableObjsMax  int64          `json:"alloc_stable_objects_max,omitempty"`
	AllocStableSeries   []StableSample `json:"alloc_stable_series,omitempty"`
	AllocStableVaries   bool           `json:"alloc_stable_varies,omitempty"`
	AllocStableCause    string         `json:"alloc_stable_varies_by,omitempty"`
	AllocExactSkipped   string         `json:"alloc_unmeasured,omitempty"`
	AllocStableSkipped  string         `json:"alloc_stable_skipped,omitempty"`
	AllocNative         *NativeRange   `json:"alloc_native,omitempty"`
	AllocNativeSeries   [][2]int64     `json:"alloc_native_series,omitempty"`
	AllocTiming         string         `json:"alloc_timing_site,omitempty"`
	AllocCause          string         `json:"alloc_varies_by,omitempty"`
	BlockNanos          int64          `json:"block_ns,omitempty"`
	TopBlock            []FuncStat     `json:"top_block,omitempty"`
	MutexNanos          int64          `json:"mutex_ns,omitempty"`
	TopMutex            []FuncStat     `json:"top_mutex,omitempty"`

	AllocRuns         int          `json:"alloc_runs,omitempty"`
	AllocBytesMax     int64        `json:"alloc_bytes_max,omitempty"`
	AllocObjectsMax   int64        `json:"alloc_objects_max,omitempty"`
	AllocHarnessBytes int64        `json:"alloc_harness_bytes,omitempty"`
	AllocHarnessObjs  int64        `json:"alloc_harness_objects,omitempty"`
	AllocStacks       []AllocStack `json:"alloc_stacks,omitempty"`

	cpu, mem *Profile
}

func (t *TestProfile) varies() bool { return t.AllocVaries || t.AllocStableVaries }

// ID is the package-qualified test name.
func (t *TestProfile) ID() string { return t.Package + "." + t.Name }

// MedianWallMS is the median of the wall samples.
func (t *TestProfile) MedianWallMS() float64 { return stats.Median(t.WallMS) }

// CPUProfile is the decoded CPU profile of the first run.
func (t *TestProfile) CPUProfile() *Profile { return t.cpu }

// AllocProfile is the decoded heap profile of the first run.
func (t *TestProfile) AllocProfile() *Profile { return t.mem }

// Result is every profiled test of a run.
type Result struct {
	Timings  []PackageTiming `json:"timings,omitempty"`
	Tests    []*TestProfile  `json:"tests"`
	Shared   []*TestProfile  `json:"shared,omitempty"`
	Jobs     int             `json:"jobs"`
	Isolated bool            `json:"isolated"`
	Note     string          `json:"note,omitempty"`
}

func testedPackages(ctx context.Context, o Options) ([]golist.Package, error) {
	pkgs, err := listPackages(ctx, o)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(pkgs, func(p golist.Package) bool { return len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 }), nil
}

// ProfileTests profiles every test of the selected packages: one process per package split by pprof labels, or one per test with Isolate.
// CPU not under any test is reported as the shared profile of its package, and block time of idle background goroutines as its idle profile.
func ProfileTests(ctx context.Context, o Options) (*Result, error) {
	o = o.withDefaults()
	pkgs, err := testedPackages(ctx, o)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "vxprof-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	res := &Result{Jobs: o.Jobs, Isolated: o.Isolate}
	if allocExactOn(o) {
		res.Note = allocNote
	}
	if o.Isolate {
		for i, pkg := range pkgs {
			tests, err := profilePackage(ctx, o, pkg, filepath.Join(dir, fmt.Sprint(i)))
			if err != nil {
				return nil, err
			}
			res.Tests = append(res.Tests, tests...)
		}
		return res, nil
	}
	tests := make([][]*TestProfile, len(pkgs))
	shared := make([][]*TestProfile, len(pkgs))
	errs := make([]error, len(pkgs))
	gates := newGates(o)
	gctx := withGates(ctx, gates)
	var wg sync.WaitGroup
	for i, pkg := range pkgs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tests[i], shared[i], errs[i] = labeledPackage(gctx, o, pkg, filepath.Join(dir, fmt.Sprint(i)))
		}()
	}
	wg.Wait()
	res.Timings = gates.timings
	for i := range pkgs {
		if errs[i] != nil {
			return nil, errs[i]
		}
		res.Tests = append(res.Tests, tests[i]...)
		res.Shared = append(res.Shared, shared[i]...)
	}
	for _, t := range res.Tests {
		t.Variable = t.varies()
	}
	return res, nil
}

func profilePackage(ctx context.Context, o Options, pkg golist.Package, dir string) ([]*TestProfile, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	bin := filepath.Join(dir, "test.bin")
	if err := engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, "", bin); err != nil {
		return nil, err
	}
	names, err := ListTests(ctx, bin, pkg.Dir)
	if err != nil {
		return nil, err
	}
	if o.Run != "" {
		re, err := regexp.Compile(o.Run)
		if err != nil {
			return nil, fmt.Errorf("-run: %w", err)
		}
		names = slices.DeleteFunc(names, func(n string) bool { return !re.MatchString(n) })
	}
	out := make([]*TestProfile, len(names))
	errs := make([]error, len(names))
	sem := make(chan struct{}, o.Jobs)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i], errs[i] = profileOne(ctx, o, pkg, bin, name, filepath.Join(dir, name))
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func profileOne(ctx context.Context, o Options, pkg golist.Package, bin, name, base string) (*TestProfile, error) {
	tp := &TestProfile{Package: pkg.ImportPath, Name: name, Passed: true}
	only := "^" + regexp.QuoteMeta(name) + "$"
	for run := range o.Runs {
		spec := RunSpec{Binary: bin, Dir: pkg.Dir, Run: only, Count: o.Repeat, Timeout: o.Timeout}
		if run == 0 {
			spec.CPU = base + ".cpu"
		}
		r, err := Exec(ctx, spec)
		if err != nil {
			return nil, err
		}
		tp.WallMS = append(tp.WallMS, float64(r.Wall.Microseconds())/1000/float64(o.Repeat))
		if !r.Passed {
			tp.Passed, tp.Output = false, r.Output
		}
	}
	var err error
	if !o.NoAlloc {
		memSpec := RunSpec{Binary: bin, Dir: pkg.Dir, Run: only, Count: o.Repeat, MemRate: o.MemRate, Mem: base + ".mem", Timeout: o.Timeout}
		if _, err = Exec(ctx, memSpec); err != nil {
			return nil, err
		}
	}
	if tp.cpu, err = readProfile(base + ".cpu"); err != nil {
		return nil, err
	}
	if tp.mem, err = readProfile(base + ".mem"); err != nil {
		return nil, err
	}
	tp.summarize(o.TopN)
	return tp, nil
}

func summarizeAll(tests []*TestProfile, n int) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, max(runtime.NumCPU(), 1))
	for _, t := range tests {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			t.summarize(n)
		}()
	}
	wg.Wait()
}

func (t *TestProfile) summarize(n int) {
	if c := t.cpu.TypeIndex("cpu"); c >= 0 {
		t.CPUNanos = t.cpu.Total(c)
		t.TopCPU = headOf(t.cpu.Top(c), n)
	}
	if a := t.mem.TypeIndex("alloc_space"); a >= 0 {
		t.AllocBytes = t.mem.Total(a)
		t.TopAlloc = headOf(t.mem.Top(a), n)
	}
}

// Payer is one test's cost inside a function.
type Payer struct {
	Test      string  `json:"test"`
	Function  string  `json:"function"`
	FlatCPU   int64   `json:"flat_cpu_ns"`
	CumCPU    int64   `json:"cum_cpu_ns"`
	FlatAlloc int64   `json:"flat_alloc_bytes"`
	CumAlloc  int64   `json:"cum_alloc_bytes"`
	SharePct  float64 `json:"cum_cpu_share_pct"`
}

// WhoPays lists the tests whose profiles contain a function whose name contains fn, biggest cumulative CPU first.
func (r *Result) WhoPays(fn string) []Payer {
	var out []Payer
	for _, t := range r.Tests {
		cpu := statsOf(t.cpu, "cpu", fn)
		alloc := statsOf(t.mem, "alloc_space", fn)
		for name, c := range cpu {
			a := alloc[name]
			p := Payer{Test: t.ID(), Function: name, FlatCPU: c.Flat, CumCPU: c.Cum, FlatAlloc: a.Flat, CumAlloc: a.Cum}
			if t.CPUNanos > 0 {
				p.SharePct = 100 * float64(c.Cum) / float64(t.CPUNanos)
			}
			out = append(out, p)
		}
		for name, a := range alloc {
			if _, seen := cpu[name]; !seen {
				out = append(out, Payer{Test: t.ID(), Function: name, FlatAlloc: a.Flat, CumAlloc: a.Cum})
			}
		}
	}
	slices.SortFunc(out, func(a, b Payer) int {
		return cmp.Or(cmp.Compare(b.CumCPU, a.CumCPU), cmp.Compare(b.CumAlloc, a.CumAlloc), strings.Compare(a.Test, b.Test), strings.Compare(a.Function, b.Function))
	})
	return out
}

func statsOf(p *Profile, column, fn string) map[string]FuncStat {
	out := map[string]FuncStat{}
	if p == nil {
		return out
	}
	for _, s := range p.Top(p.TypeIndex(column)) {
		if strings.Contains(s.Name, fn) {
			out[s.Name] = s
		}
	}
	return out
}

// Merged returns one pprof profile of every test with cpu and alloc columns, each sample labelled with its test.
func (r *Result) Merged() *Profile {
	b := NewBuilder([]ValueType{{"cpu", "nanoseconds"}, {"alloc_space", "bytes"}, {"alloc_objects", "count"}})
	for _, t := range slices.Concat(r.Tests, r.Shared) {
		labels := []Label{{"test", t.ID()}}
		b.Add(t.cpu, columnMap(t.cpu, map[string]int{"cpu": 0}), labels)
		b.Add(t.mem, columnMap(t.mem, map[string]int{"alloc_space": 1, "alloc_objects": 2}), labels)
	}
	return b.Profile()
}

func columnMap(p *Profile, dest map[string]int) []int {
	out := make([]int, len(p.SampleTypes))
	for i, t := range p.SampleTypes {
		d, ok := dest[t.Type]
		if !ok {
			d = -1
		}
		out[i] = d
	}
	return out
}
