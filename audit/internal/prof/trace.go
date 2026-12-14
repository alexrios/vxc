package prof

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

var failLine = regexp.MustCompile(`^--- FAIL: (\S+) `)

const traceWindowsEnv = "VXPROF_WINDOWS"

const traceHelperSource = `package %s

import (
	"os"
	"runtime"
	"sync"
	"time"
)

var (
	vxprofTraceOrigin = time.Now()
	vxprofTraceMu     sync.Mutex
	vxprofTraceOpen   = map[string][2]int64{}
	vxprofTraceMem    runtime.MemStats
)

func vxprofTraceGCs() int64 {
	runtime.ReadMemStats(&vxprofTraceMem)
	return int64(vxprofTraceMem.NumGC)
}

func init() {
	vxprofStart = append(vxprofStart, func(name string) {
		gcs := vxprofTraceGCs()
		at := int64(time.Since(vxprofTraceOrigin))
		vxprofTraceMu.Lock()
		vxprofTraceOpen[name] = [2]int64{at, gcs}
		vxprofTraceMu.Unlock()
	})
	vxprofEnd = append(vxprofEnd, func(name string) {
		at := int64(time.Since(vxprofTraceOrigin))
		gcs := vxprofTraceGCs()
		vxprofTraceMu.Lock()
		open := vxprofTraceOpen[name]
		delete(vxprofTraceOpen, name)
		vxprofTraceMu.Unlock()
		f, err := os.OpenFile(os.Getenv(%q), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		vxprofRecord(f, "", name, 3, open[0], at, gcs-open[1])
		f.Close()
	})
}
`

var traceExtra = labeledExtra{
	Name: "trace",
	Helper: func(pkgName string) []byte {
		return isolateImports(fmt.Appendf(nil, traceHelperSource, pkgName, traceWindowsEnv))
	},
}

// TraceOptions selects the packages to trace, the test filter and where the trace files go.
type TraceOptions struct {
	Root     string
	Patterns []string
	Tags     string
	Run      string
	Dir      string
	Timeout  time.Duration
	Env      []string
	Now      func() time.Time
}

// TestWindow is the wall window of one top-level test in its package process, with the GC cycles that ran inside it.
type TestWindow struct {
	Name     string        `json:"name"`
	Passed   bool          `json:"passed"`
	Start    time.Duration `json:"start_ns"`
	End      time.Duration `json:"end_ns"`
	GCCycles int           `json:"gc_cycles"`
}

// PackageTrace is the native execution trace of one test binary, its per-test windows and the tests with no window.
type PackageTrace struct {
	Package  string        `json:"package"`
	File     string        `json:"file"`
	Wall     time.Duration `json:"wall_ns"`
	GCCycles int           `json:"gc_cycles"`
	Tests    []TestWindow  `json:"tests"`
	Missing  []string      `json:"missing,omitempty"`
}

// TraceResult is every traced package, in load order.
type TraceResult struct {
	Packages []PackageTrace `json:"packages"`
}

// Trace runs each selected package's labeled test binary once with -test.trace and returns its trace file with the window of every test.
// The windows and the collections inside them are stamped in the test binary on its monotonic clock, so they do not depend on how output is read; o.Now only times the whole run.
func Trace(ctx context.Context, o TraceOptions) (*TraceResult, error) {
	if len(o.Patterns) == 0 {
		o.Patterns = []string{"./..."}
	}
	pkgs, err := testedPackages(ctx, Options{Root: o.Root, Tags: o.Tags, Patterns: o.Patterns})
	if err != nil {
		return nil, err
	}
	dir := o.Dir
	if dir == "" {
		if dir, err = os.MkdirTemp("", "vxprof-trace-"); err != nil {
			return nil, fmt.Errorf("trace dir: %w", err)
		}
	}
	res := &TraceResult{}
	for i, pkg := range pkgs {
		pt, err := tracePackage(ctx, o, pkg, filepath.Join(dir, strconv.Itoa(i)))
		if err != nil {
			return nil, err
		}
		res.Packages = append(res.Packages, pt)
	}
	return res, nil
}

func tracePackage(ctx context.Context, o TraceOptions, pkg golist.Package, dir string) (PackageTrace, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return PackageTrace{}, fmt.Errorf("trace dir: %w", err)
	}
	extras := []labeledExtra{traceExtra}
	overlay, err := labelTests(pkg, labelDirFor(pkg, extras), extras)
	if err != nil {
		return PackageTrace{}, err
	}
	bin := labelBinary(pkg, "trace:"+o.Tags)
	if err := engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, overlay, bin); err != nil {
		return PackageTrace{}, err
	}
	names, err := testNames(pkg)
	if err != nil {
		return PackageTrace{}, err
	}
	run := "^Test"
	if o.Run != "" {
		run = o.Run
		re, err := regexp.Compile(o.Run)
		if err != nil {
			return PackageTrace{}, fmt.Errorf("-run: %w", err)
		}
		names = slices.DeleteFunc(names, func(n string) bool { return !re.MatchString(n) })
	}
	file := filepath.Join(dir, "trace.out")
	windowsFile := filepath.Join(dir, "windows.txt")
	_ = os.Remove(windowsFile)
	args := []string{"-test.run=" + run, "-test.trace=" + file}
	if o.Timeout > 0 {
		args = append(args, "-test.timeout="+o.Timeout.String())
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = pkg.Dir
	cmd.Env = append(slices.Clone(o.Env), traceWindowsEnv+"="+windowsFile)
	start := o.Now()
	out, _ := cmd.CombinedOutput()
	wall := o.Now().Sub(start)
	if fi, err := os.Stat(file); err != nil || fi.Size() == 0 {
		return PackageTrace{}, fmt.Errorf("trace %s: no trace file written", pkg.ImportPath)
	}
	windows, err := readWindows(windowsFile, failedTests(string(out)))
	if err != nil {
		return PackageTrace{}, err
	}
	pt := PackageTrace{Package: pkg.ImportPath, File: file, Wall: wall, Tests: windows}
	seen := map[string]bool{}
	for _, w := range windows {
		seen[w.Name] = true
		pt.GCCycles += w.GCCycles
	}
	for _, n := range names {
		if !seen[n] {
			pt.Missing = append(pt.Missing, n)
		}
	}
	return pt, nil
}

func failedTests(out string) map[string]bool {
	failed := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if m := failLine.FindStringSubmatch(line); m != nil {
			failed[m[1]] = true
		}
	}
	return failed
}

func readWindows(path string, failed map[string]bool) ([]TestWindow, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("trace windows: %w", err)
	}
	var windows []TestWindow
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 || strings.Contains(f[0], "/") {
			continue
		}
		start, e1 := strconv.ParseInt(f[1], 10, 64)
		end, e2 := strconv.ParseInt(f[2], 10, 64)
		gcs, e3 := strconv.Atoi(f[3])
		if e1 != nil || e2 != nil || e3 != nil {
			continue
		}
		windows = append(windows, TestWindow{Name: f[0], Passed: !failed[f[0]], Start: time.Duration(start), End: time.Duration(end), GCCycles: gcs})
	}
	slices.SortFunc(windows, func(a, b TestWindow) int { return cmp.Compare(a.Start, b.Start) })
	return windows, nil
}
