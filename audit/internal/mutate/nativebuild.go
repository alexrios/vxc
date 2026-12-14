package mutate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/test/build"
)

// Builders: how the test binaries of the audit are compiled.
const (
	// BuilderGo runs go test -c.
	BuilderGo = "go"
	// BuilderNative compiles with vxtest's builder and goes back to go test -c for any build it cannot do yet.
	BuilderNative = "native"
)

var nativeBuilt atomic.Int64

func (o Options) nativeBuilder() bool { return o.Builder == BuilderNative }

func (m *modRun) nativeObjects() *build.Objects {
	m.objsOnce.Do(func() {
		dir := filepath.Join(m.dir, "native-objects")
		if m.opts.CacheDir != "" {
			dir = filepath.Join(m.opts.CacheDir, "native-objects")
		}
		m.objs = build.NewObjects(dir, m.opts.Clock.Now)
	})
	return m.objs
}

func (o Options) nativeTags() []string {
	if o.Tags == "" {
		return nil
	}
	return strings.Split(o.Tags, ",")
}

func (m *modRun) schemataInstrument() build.Instrument {
	return build.Instrument{Tags: m.opts.nativeTags(), Overlay: m.replace}
}

func (m *modRun) coverInstrument() build.Instrument {
	paths := strings.Split(m.coverpkg, ",")
	return build.Instrument{Tags: m.opts.nativeTags(), Cover: &build.Cover{Mode: "set", Patterns: paths, Selected: paths}}
}

func nativePackage(l golist.Package) (build.Package, bool) {
	if l.Module == nil || l.Module.Path == "" || len(l.CFiles) > 0 {
		return build.Package{}, false
	}
	return build.Package{
		ImportPath: l.ImportPath, Dir: l.Dir, ModulePath: l.Module.Path, GoVersion: l.Module.GoVersion,
		GoFiles: l.GoFiles, TestGoFiles: l.TestGoFiles, XTestGoFiles: l.XTestGoFiles,
		SFiles: l.SFiles, SysoFiles: l.SysoFiles, CgoFiles: l.CgoFiles,
	}, true
}

func (p *pkgRun) nativeTestBinary(ctx context.Context, kind, out string, in build.Instrument) (time.Duration, string, bool) {
	pkg, ok := nativePackage(p.pkg)
	if !ok {
		return 0, "", false
	}
	start := p.opts.Clock.Now()
	env := append(p.opts.Host.List(), childEnv(p.opts.Env)...)
	objs := p.mod.nativeObjects()
	b, err := build.ResolveScheduled(ctx, p.pkg.Dir, env, in, []build.Package{pkg}, objs)
	if errors.Is(err, build.ErrUnsupported) {
		b, err = build.Resolve(ctx, p.pkg.Dir, env, in, []build.Package{pkg})
	}
	if err != nil {
		return 0, "", false
	}
	defer b.Close()
	if os.MkdirAll(filepath.Dir(out), 0o755) != nil {
		return 0, "", false
	}
	err = build.Build(ctx, build.Request{Package: pkg, Binary: out, Work: filepath.Join(p.tmp, "native-"+kind), Env: env, Instrument: in, Batch: b, Objects: objs})
	if ce, isCompile := errors.AsType[*build.CompileError](err); isCompile {
		return p.opts.Clock.Since(start), engine.FirstErrorLine([]byte(ce.Output)), true
	}
	if err != nil {
		return 0, "", false
	}
	nativeBuilt.Add(1)
	return p.opts.Clock.Since(start), "", true
}
