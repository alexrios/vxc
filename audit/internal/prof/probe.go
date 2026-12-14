package prof

import (
	"cmp"
	"context"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/stats"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ProbeOptions adds the function filter and the exact-timing switch to Options.
type ProbeOptions struct {
	Options
	Only     string
	Exact    bool
	NoRefine bool
}

// FuncProbe is the exact count and inclusive time of one function.
type FuncProbe struct {
	FuncInfo
	Calls   int64 `json:"calls"`
	TotalNS int64 `json:"total_ns"`
	Skipped bool  `json:"skipped_tiny,omitempty"`
}

// ProbeResult is the exact profile of one package and what the probes cost.
type ProbeResult struct {
	Package     string      `json:"package"`
	Funcs       []FuncProbe `json:"funcs"`
	BaseMS      float64     `json:"base_ms"`
	ProbedMS    float64     `json:"probed_ms"`
	OverheadPct float64     `json:"overhead_pct"`
	Runs        int         `json:"runs"`
	FirstPass   float64     `json:"first_pass_overhead_pct,omitempty"`
}

func compileOnly(only string) (*regexp.Regexp, error) {
	if only == "" {
		return nil, nil
	}
	re, err := regexp.Compile(only)
	if err != nil {
		return nil, fmt.Errorf("-only: %w", err)
	}
	return re, nil
}

// Probe counts calls and sums inclusive time of the package functions, with no source edit, and measures the wall overhead of doing so.
// Time is inclusive: recursive calls are counted once per frame.
func Probe(ctx context.Context, o ProbeOptions) ([]ProbeResult, error) {
	o.Options = o.withDefaults()
	only, err := compileOnly(o.Only)
	if err != nil {
		return nil, err
	}
	pkgs, err := testedPackages(ctx, o.Options)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "vxprof-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	var out []ProbeResult
	for i, pkg := range pkgs {
		pdir := filepath.Join(dir, strconv.Itoa(i))
		r, err := probePackage(ctx, o, pkg, only, pdir)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, nil
}

const (
	refineAbovePct = 100
	tinyMinCalls   = 100000
	tinyMaxNS      = 200
)

func tinyFuncs(funcs []FuncProbe) map[string]bool {
	tiny := map[string]bool{}
	for _, f := range funcs {
		if f.Calls >= tinyMinCalls && f.TotalNS/f.Calls < tinyMaxNS {
			tiny[f.Name] = true
		}
	}
	return tiny
}

func probePackage(ctx context.Context, o ProbeOptions, pkg golist.Package, only *regexp.Regexp, dir string) (*ProbeResult, error) {
	inst, err := Instrument(pkg, only, nil, o.Exact, dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg.ImportPath, err)
	}
	r, err := measureProbe(ctx, o, pkg.ImportPath, pkg.Dir, dir, inst)
	if err != nil || o.NoRefine || r.OverheadPct <= refineAbovePct {
		return r, err
	}
	tiny := tinyFuncs(r.Funcs)
	second, err := Instrument(pkg, only, tiny, o.Exact, dir+"-refined")
	if err != nil || len(tiny) == 0 {
		return r, nil
	}
	r2, err := measureProbe(ctx, o, pkg.ImportPath, pkg.Dir, dir+"-refined", second)
	if err != nil {
		return nil, err
	}
	for _, f := range r.Funcs {
		if tiny[f.Name] {
			f.Skipped = true
			r2.Funcs = append(r2.Funcs, f)
		}
	}
	r2.FirstPass = r.OverheadPct
	return r2, nil
}

func measureProbe(ctx context.Context, o ProbeOptions, importPath, pkgDir, dir string, inst *Instrumented) (*ProbeResult, error) {
	plain, probed := filepath.Join(dir, "plain.bin"), filepath.Join(dir, "probed.bin")
	if err := engine.BuildTest(ctx, o.Root, importPath, o.Tags, "", plain); err != nil {
		return nil, err
	}
	if err := engine.BuildTest(ctx, o.Root, importPath, o.Tags, inst.Overlay, probed); err != nil {
		return nil, err
	}
	counts := filepath.Join(dir, "counts.txt")
	var base, with []float64
	for range max(o.Runs, 3) {
		b, err := Exec(ctx, RunSpec{Binary: plain, Dir: pkgDir, Run: o.Run, Count: o.Repeat, Timeout: o.Timeout})
		if err != nil {
			return nil, err
		}
		p, err := Exec(ctx, RunSpec{Binary: probed, Dir: pkgDir, Run: o.Run, Count: o.Repeat, Timeout: o.Timeout, Env: []string{"VXPROF_OUT=" + counts}})
		if err != nil {
			return nil, err
		}
		base, with = append(base, ms(b.Wall)), append(with, ms(p.Wall))
	}
	funcs, err := readCounts(counts, inst.Funcs)
	if err != nil {
		return nil, err
	}
	r := &ProbeResult{Package: importPath, Funcs: funcs, BaseMS: stats.Median(base), ProbedMS: stats.Median(with), Runs: len(base)}
	if r.BaseMS > 0 {
		r.OverheadPct = 100 * (r.ProbedMS - r.BaseMS) / r.BaseMS
	}
	return r, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func readCounts(path string, funcs []FuncInfo) ([]FuncProbe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("probe output: %w (did the tests run?)", err)
	}
	var out []FuncProbe
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		id, err1 := strconv.Atoi(f[0])
		calls, err2 := strconv.ParseInt(f[1], 10, 64)
		ns, err3 := strconv.ParseInt(f[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || id < 0 || id >= len(funcs) || calls == 0 {
			continue
		}
		out = append(out, FuncProbe{FuncInfo: funcs[id], Calls: calls, TotalNS: ns})
	}
	slices.SortFunc(out, func(a, b FuncProbe) int {
		return cmp.Or(cmp.Compare(b.TotalNS, a.TotalNS), strings.Compare(a.Name, b.Name))
	})
	return out, nil
}
