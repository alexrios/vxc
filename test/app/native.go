package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
	"github.com/versatile-sh/vxc/test/recovery"
)

func (o options) vetCache() string {
	return o.sharedCache("VXTEST_VET_CACHE", "vet")
}

func (o options) vetFactCache() string {
	return o.sharedCache("VXTEST_VETFACT_CACHE", "vetfacts")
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

type nativeShare struct {
	ld     loaded
	groups map[string][]build.Package
	mu     sync.Mutex
	runs   map[string]*shareRun
}

type shareRun struct {
	once  sync.Once
	batch *build.Batch
	err   error
}

func newNativeShare(pkgs []*load.Package, ld loaded) *nativeShare {
	s := &nativeShare{ld: ld, groups: map[string][]build.Package{}, runs: map[string]*shareRun{}}
	for _, p := range pkgs {
		if bp, ok := nativePackage(p); ok {
			s.groups[p.Module.Dir] = append(s.groups[p.Module.Dir], bp)
		}
	}
	return s
}

func (s *nativeShare) resolve(ctx context.Context, dir string, o options, objs *build.Objects, env []string, in build.Instrument) (*build.Batch, error) {
	s.mu.Lock()
	r, ok := s.runs[dir]
	if !ok {
		r = &shareRun{}
		s.runs[dir] = r
	}
	s.mu.Unlock()
	r.once.Do(func() {
		if members := s.groups[dir]; len(members) > 0 {
			r.batch, r.err = resolveBatch(ctx, o.build, objs, env, in, members, s.source(dir, o, in))
		}
	})
	return r.batch, r.err
}

func (s *nativeShare) source(dir string, o options, in build.Instrument) *build.Source {
	if o.build != "scheduled" || s.ld.res == nil || !slices.Equal(in.Tags, s.ld.cfg.Tags) || o.env.get("VXTEST_LOAD_GRAPH") == "off" {
		return nil
	}
	src, err := build.SourceFromLoad(s.ld.res, s.ld.env, s.ld.cfg.Tags, dir)
	if err != nil {
		if debug.Enabled() {
			debug.Event("test.build", "load graph", err.Error())
		}
		return nil
	}
	return src
}

func (s *nativeShare) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.runs {
		r.batch.Close()
	}
}

func nativeBuild(ctx context.Context, dst string, pkgs []*load.Package, o options, workers int, in build.Instrument) ([]*load.Package, map[string]error) {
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
	resolved := map[string]*build.Batch{}
	failed := map[string]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	phase("-", "resolve_start")
	for dir, members := range groups {
		wg.Go(func() {
			defer recovery.Catch(ctx)
			var b *build.Batch
			var err error
			if o.natShare != nil {
				b, err = o.natShare.resolve(ctx, dir, o, objs, env, in)
			} else {
				b, err = resolveBatch(ctx, o.build, objs, env, in, members, nil)
			}
			mu.Lock()
			resolved[dir], failed[dir] = b, err
			mu.Unlock()
		})
	}
	wg.Wait()
	phase("-", "resolve_end")
	gate := make(chan struct{}, max(1, workers))
	errs := make([]error, len(pkgs))
	built := make([]bool, len(pkgs))
	for i, p := range pkgs {
		if native[i] == nil || failed[p.Module.Dir] != nil {
			continue
		}
		gate <- struct{}{}
		wg.Go(func() {
			defer recovery.Done(ctx, func() { <-gate })
			errs[i] = buildNative(ctx, dst, *native[i], env, resolved[p.Module.Dir], objs, in)
			built[i] = errs[i] == nil
		})
	}
	wg.Wait()
	if o.natShare == nil {
		for _, b := range resolved {
			b.Close()
		}
	}
	var left []*load.Package
	failures := map[string]error{}
	for i, p := range pkgs {
		switch {
		case built[i]:
		case reportable(errs[i]):
			failures[p.ImportPath] = errs[i]
		default:
			left = append(left, p)
		}
	}
	return left, failures
}

func reportable(err error) bool {
	if ce, ok := errors.AsType[*build.CompileError](err); ok {
		return ce.Tool == "compile" || ce.Tool == "parse"
	}
	return false
}

func resolveBatch(ctx context.Context, mode string, objs *build.Objects, env []string, in build.Instrument, members []build.Package, src *build.Source) (*build.Batch, error) {
	if mode == "scheduled" {
		b, err := build.ResolveScheduledFrom(ctx, members[0].Dir, env, in, members, objs, src)
		if err == nil || !errors.Is(err, build.ErrUnsupported) {
			return b, err
		}
		if debug.Enabled() {
			debug.Event("test.build", "scheduled", err.Error())
		}
	}
	return build.Resolve(ctx, members[0].Dir, env, in, members)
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
