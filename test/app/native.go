package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
	"github.com/versatile-sh/vxc/test/recovery"
)

func (o options) vetCache() string {
	return o.sharedCache("VXTEST_VET_CACHE", "vet")
}

func (o options) objects() *build.Objects {
	if o.cache == "" {
		return nil
	}
	return build.NewObjects(o.sharedCache("VXTEST_OBJECT_CACHE", "obj"), time.Now)
}

func (o options) sharedCache(override, name string) string {
	if d := o.env.get(override); d != "" {
		return d
	}
	if o.cache != "" && o.goCache != "" && o.goCache != "off" {
		d := filepath.Join(o.goCache, "vxtest", name)
		if os.MkdirAll(d, 0o750) == nil {
			return d
		}
	}
	if o.cache == "" {
		return ""
	}
	return filepath.Join(o.cache, name)
}

func nativeBuild(ctx context.Context, dst string, pkgs []*load.Package, o options, workers int, in build.Instrument) []*load.Package {
	native := make([]*build.Package, len(pkgs))
	groups := map[string][]build.Package{}
	for i, p := range pkgs {
		if bp, ok := nativePackage(p); ok {
			native[i] = &bp
			groups[p.Module.Dir] = append(groups[p.Module.Dir], bp)
		}
	}
	env := environ(ctx)
	objs := o.objects()
	gate := make(chan struct{}, max(1, workers))
	built := make([]bool, len(pkgs))
	reach := closureSizes(pkgs)
	var wg sync.WaitGroup
	for dir := range groups {
		var order []int
		for i := range pkgs {
			if native[i] != nil && pkgs[i].Module.Dir == dir {
				order = append(order, i)
			}
		}
		slices.SortStableFunc(order, func(a, b int) int { return reach[pkgs[a]] - reach[pkgs[b]] })
		wg.Go(func() {
			defer recovery.Catch(ctx)
			var builds sync.WaitGroup
			for _, chunk := range resolveChunks(order) {
				phase("-", "resolve_start")
				members := make([]build.Package, len(chunk))
				for k, i := range chunk {
					members[k] = *native[i]
				}
				b, err := build.Resolve(ctx, members[0].Dir, env, in, members)
				phase("-", "resolve_end")
				if err != nil {
					continue
				}
				for _, i := range chunk {
					builds.Go(func() {
						gate <- struct{}{}
						defer recovery.Done(ctx, func() { <-gate })
						built[i] = buildNative(ctx, dst, *native[i], env, b, objs, in) == nil
					})
				}
			}
			builds.Wait()
		})
	}
	wg.Wait()
	var left []*load.Package
	for i, p := range pkgs {
		if !built[i] {
			left = append(left, p)
		}
	}
	return left
}

func nativePackage(p *load.Package) (build.Package, bool) {
	if p.Module == nil || p.Err != nil {
		return build.Package{}, false
	}
	return build.Package{
		ImportPath: p.ImportPath, Dir: p.Dir, ModulePath: p.Module.Path, GoVersion: p.Module.GoVersion, ModuleVersion: p.Module.Version,
		GoFiles: p.GoFiles, TestGoFiles: p.TestGoFiles, XTestGoFiles: p.XTestGoFiles,
		SFiles: p.SFiles, SysoFiles: p.SysoFiles, CgoFiles: p.CgoFiles,
	}, true
}

func buildNative(ctx context.Context, dst string, p build.Package, env []string, b *build.Batch, objs *build.Objects, in build.Instrument) error {
	work, err := os.MkdirTemp(dst, ".native-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	bin := filepath.Join(work, execName(p.ImportPath)+".test")
	req := build.Request{Package: p, Binary: bin, Work: filepath.Join(work, "w"), Env: env, Batch: b, Objects: objs, Instrument: in}
	phase(p.ImportPath, "build_start")
	if err := build.Build(ctx, req); err != nil {
		return err
	}
	phase(p.ImportPath, "build_end")
	return os.Rename(bin, filepath.Join(dst, execName(p.ImportPath)+".test"))
}

func resolveChunks(order []int) [][]int {
	n := len(order)
	if n < 12 {
		return [][]int{order}
	}
	first, second := max(1, n/8), max(1, n/3)
	return [][]int{order[:first], order[first:second], order[second:]}
}
