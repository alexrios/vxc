package prof

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	nativeRangeRuns = 4
	nativeMaxTests  = 48
)

// StableSample is one measured pass of one test: the stage that ran it, the pass inside that process, and what it allocated.
type StableSample struct {
	Stage   int   `json:"stage"`
	Pass    int   `json:"pass"`
	Bytes   int64 `json:"bytes"`
	Objects int64 `json:"objects"`
	GCs     int64 `json:"gcs"`
}

// NativeRange is what a plain go test binary allocated for one test across separate executions, counted from the frames of the test itself.
type NativeRange struct {
	Runs       int   `json:"runs"`
	BytesMin   int64 `json:"bytes_min"`
	BytesMax   int64 `json:"bytes_max"`
	ObjectsMin int64 `json:"objects_min"`
	ObjectsMax int64 `json:"objects_max"`
}

// Varies reports whether the plain binary allocated a different amount in some execution.
func (n NativeRange) Varies() bool { return n.BytesMin != n.BytesMax || n.ObjectsMin != n.ObjectsMax }

// String is the one-line verdict printed under a test whose stable allocation varies.
func (n NativeRange) String() string {
	if n.Varies() {
		return fmt.Sprintf("varies in native too: %d..%d B, %d..%d objects over %d runs", n.BytesMin, n.BytesMax, n.ObjectsMin, n.ObjectsMax, n.Runs)
	}
	return fmt.Sprintf("stable in native: %d B, %d objects over %d runs", n.BytesMin, n.ObjectsMin, n.Runs)
}

func (n *NativeRange) add(bytes, objects int64) {
	if n.Runs == 0 {
		n.BytesMin, n.BytesMax, n.ObjectsMin, n.ObjectsMax = bytes, bytes, objects, objects
	}
	n.Runs++
	n.BytesMin, n.BytesMax = min(n.BytesMin, bytes), max(n.BytesMax, bytes)
	n.ObjectsMin, n.ObjectsMax = min(n.ObjectsMin, objects), max(n.ObjectsMax, objects)
}

func needsNativeCheck(t *TestProfile, all bool) bool {
	if !t.AllocStable || !t.AllocStableVaries {
		return false
	}
	if all {
		return true
	}
	return strings.HasPrefix(t.AllocStableCause, "unverified") || strings.HasPrefix(t.AllocStableCause, "process:")
}

func runNativeRanges(ctx context.Context, o Options, pkg golist.Package, dir string, tests map[string]*TestProfile, tm *PackageTiming) error {
	picked := map[string]*TestProfile{}
	var names []string
	for name, t := range tests {
		if !strings.HasPrefix(name, "(") && needsNativeCheck(t, o.AllocNativeAll) {
			picked[name] = t
			names = append(names, name)
		}
	}
	if len(names) > nativeMaxTests {
		slices.SortFunc(names, func(a, b string) int {
			return cmp.Or(cmp.Compare(picked[a].MedianWallMS(), picked[b].MedianWallMS()), strings.Compare(a, b))
		})
		for _, name := range names[nativeMaxTests:] {
			delete(picked, name)
		}
		names = names[:nativeMaxTests]
	}
	if len(names) == 0 {
		return nil
	}
	began := clock()
	bin := filepath.Join(dir, "native.bin")
	releaseBuild := holdBuild(ctx)
	err := engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, "", bin)
	releaseBuild()
	if err != nil {
		return err
	}
	run := namesRegexp(names)
	ranges := map[string]*NativeRange{}
	for i := range nativeRangeRuns {
		path := filepath.Join(dir, fmt.Sprintf("native%d.mem", i))
		release := holdStable(ctx)
		home, cleanup := freshHome(ctx)
		_, err := Exec(ctx, RunSpec{Binary: bin, Dir: pkg.Dir, Run: run, Count: 1, Mem: path, MemRate: 1, CPUs: cpusFor(ctx, true), Timeout: o.Timeout, Env: home})
		cleanup()
		release()
		if err != nil {
			return err
		}
		p, err := readProfile(path)
		_ = os.Remove(path)
		if err != nil {
			return err
		}
		bi, oi := p.TypeIndex("alloc_space"), p.TypeIndex("alloc_objects")
		if bi < 0 || oi < 0 {
			return fmt.Errorf("native series run %d of %s wrote no allocation profile", i, pkg.ImportPath)
		}
		sums := map[string][2]int64{}
		for _, s := range p.Samples {
			if owner := frameOwner(p, s, picked); owner != "" {
				v := sums[owner]
				sums[owner] = [2]int64{v[0] + s.Values[bi], v[1] + s.Values[oi]}
			}
		}
		for _, name := range names {
			if ranges[name] == nil {
				ranges[name] = &NativeRange{}
			}
			ranges[name].add(sums[name][0], sums[name][1])
		}
	}
	for name, r := range ranges {
		picked[name].AllocNative = r
	}
	tm.NativeMS = ms(clock().Sub(began))
	return nil
}

func runNativeSeries(ctx context.Context, o Options, pkg golist.Package, dir, run string, tests map[string]*TestProfile, tm *PackageTiming) error {
	picked := map[string]*TestProfile{}
	for name, t := range tests {
		if !strings.HasPrefix(name, "(") && t.Passed {
			picked[name] = t
		}
	}
	if len(picked) == 0 {
		return nil
	}
	began := clock()
	bin := nativeBinary(pkg, o.Tags)
	releaseBuild := holdBuild(ctx)
	err := engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, "", bin)
	releaseBuild()
	if err != nil {
		return err
	}
	for i := range o.AllocNativeReps {
		path := filepath.Join(dir, fmt.Sprintf("series%d.mem", i))
		spec, cleanup := nativeSeriesSpec(ctx, o, bin, pkg.Dir, run, path)
		releaseRun, releaseExact := holdRun(ctx), holdExact(ctx)
		_, err := Exec(ctx, spec)
		releaseExact()
		releaseRun()
		cleanup()
		if err != nil {
			return err
		}
		p, err := readProfile(path)
		_ = os.Remove(path)
		if err != nil {
			return err
		}
		bi, oi := p.TypeIndex("alloc_space"), p.TypeIndex("alloc_objects")
		if bi < 0 || oi < 0 {
			return fmt.Errorf("native series run %d of %s wrote no allocation profile", i, pkg.ImportPath)
		}
		sums := map[string][2]int64{}
		for _, s := range p.Samples {
			if owner := frameOwner(p, s, picked); owner != "" {
				v := sums[owner]
				sums[owner] = [2]int64{v[0] + s.Values[bi], v[1] + s.Values[oi]}
			}
		}
		for name, t := range picked {
			t.AllocNativeSeries = append(t.AllocNativeSeries, sums[name])
		}
	}
	tm.NativeMS += ms(clock().Sub(began))
	return nil
}

func nativeSeriesSpec(ctx context.Context, o Options, bin, dir, run, mem string) (RunSpec, func()) {
	spec, cleanup := exactSpec(ctx, o, bin, dir, run)
	spec.Native, spec.Mem, spec.MemRate = true, mem, 1
	return spec, cleanup
}
