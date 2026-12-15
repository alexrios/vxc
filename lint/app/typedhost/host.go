// Package typedhost links the typed engine into a binary: it runs a typed request in this process or serves requests on a
// daemon socket, so the syntax-only vxlint that does not import it links none of the engine.
package typedhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/memory"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic/settings"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec"
	"github.com/versatile-sh/vxc/lint/typed/native/spancheck"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Host runs the typed engine of this binary; the zero value is ready to use.
type Host struct{}

const (
	typedMinPercent = 100
	typedMaxPercent = 100
)

var _ typedapi.Host = Host{}

type tuning struct {
	levers    typed.Levers
	listCache bool
	budget    int64
}

var leverSwitches = map[string]func(*tuning){
	"signature-deps": func(t *tuning) { t.levers.SignatureOnlyDeps = false },
	"cutoff":         func(t *tuning) { t.levers.Cutoff = false },
	"prefilter":      func(t *tuning) { t.levers.Prefilter = false },
	"critical-path":  func(t *tuning) { t.levers.CriticalPath = false },
	"printf-scan":    func(t *tuning) { t.levers.PrintfScan = false },
	"scoped-facts":   func(t *tuning) { t.levers.ScopedFacts = false },
	"shared-imports": func(t *tuning) { t.levers.SharedImports = false },
	"export-data":    func(t *tuning) { t.levers.ExportData = false },
	"vendor-deps":    func(t *tuning) { t.levers.VendorDeps = false },
	"list-cache":     func(t *tuning) { t.listCache = false },
	"memory-budget":  func(t *tuning) { t.budget = 0 },
}

var loaders = map[string]func(r typedapi.Request, cacheDir string) typed.Lister{
	"kit": func(r typedapi.Request, cacheDir string) typed.Lister {
		return typed.KitLoad{Tags: r.Tags, Environ: environOr(r.Environ), CacheDir: cacheDir}
	},
	"go-list": func(r typedapi.Request, _ string) typed.Lister { return typed.GoList{Tags: r.Tags, Environ: r.Environ} },
}

func known[V any](m map[string]V) string { return strings.Join(slices.Sorted(maps.Keys(m)), ", ") }

func tune(off []string) (tuning, error) {
	t := tuning{levers: typed.AllLevers(), listCache: true, budget: typed.BudgetFor(debug.SetMemoryLimit(-1))}
	for _, name := range off {
		sw, ok := leverSwitches[name]
		if !ok {
			return t, fmt.Errorf("unknown lever %q; known levers: %s", name, known(leverSwitches))
		}
		sw(&t)
	}
	return t, nil
}

type state struct {
	mem      *cache.Memory
	universe *typed.Universe
}

// Run runs one typed request in this process.
func (Host) Run(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
	return run(ctx, r, state{})
}

// NewSession returns a runner that shares an in-memory cache and Universe across calls.
func (Host) NewSession() func(context.Context, typedapi.Request) (typedapi.Outcome, error) {
	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse()}
	return func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		return run(ctx, r, st)
	}
}

var runMu sync.Mutex

func run(ctx context.Context, r typedapi.Request, st state) (typedapi.Outcome, error) {
	runMu.Lock()
	defer runMu.Unlock()
	t, err := tune(r.Off)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	newLister, ok := loaders[r.Loader]
	if !ok {
		return typedapi.Outcome{}, fmt.Errorf("unknown loader %q; known loaders: %s", r.Loader, known(loaders))
	}
	as, err := typed.Select(r.Names)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	if r.Golangci {
		for i := range as {
			switch as[i].Name {
			case "gocritic":
				as[i].Configure = gocritic.ConfigureQuiet
			case "spancheck":
				as[i].Configure = spancheck.ConfigureGolangci
			}
		}
	}
	as, err = typed.ConfigureAt(as, r.Settings, r.Cwd)
	if err != nil {
		if te, ok := errors.AsType[*typedapi.TestifylintError](err); ok && r.Golangci {
			return typedapi.Outcome{}, runnerFailure("testifylint: " + te.Error())
		}
		if se, ok := errors.AsType[*settings.SettingsError](err); ok && r.Golangci {
			return typedapi.Outcome{}, &typedapi.ExitError{Code: 3, Err: fmt.Errorf("level=error msg=%q", "[linters_context] gocritic: invalid settings: "+se.Golangci)}
		}
		return typedapi.Outcome{}, err
	}
	sc, err := typed.StaticcheckFor(r.Settings)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	salt, err := json.Marshal(r.Settings)
	if err != nil {
		return typedapi.Outcome{}, err
	}
	if slices.ContainsFunc(as, func(a typed.Analyzer) bool { return a.ConfigureAt != nil }) {
		salt = append(salt, r.Cwd...)
	}
	if slices.ContainsFunc(as, func(a typed.Analyzer) bool { return a.Name == "gosec" }) {
		if key := gosec.UseEnviron(environOr(r.Environ)); key != "" {
			salt = append(salt, "\x00"+key...)
		}
	}
	var store, deps cache.Store
	var remote cache.Tolerant
	var index *cache.Files
	loadDir := ""
	if !r.NoCache {
		root, err := typedapi.CacheRoot(r.CacheDir)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		if r.Remote != "" {
			rs, err := remoteStore(r.Remote, r.Environ)
			if err != nil {
				return typedapi.Outcome{}, err
			}
			if r.RemoteReadOnly {
				rs = cache.ReadOnly{Store: rs}
			}
			remote = cache.NewTolerant(rs)
		}
		tier := func(dir string) cache.Store {
			var s cache.Store = cache.Dir(filepath.Join(root, dir))
			if remote.Store != nil {
				s = cache.Layered{Fast: s, Slow: remote}
			}
			if st.mem != nil {
				s = cache.Layered{Fast: st.mem, Slow: s}
			}
			return s
		}
		store, deps, loadDir = tier(typedapi.ProjectTier), tier(typedapi.DepsTier), filepath.Join(root, "load")
		index, _ = cache.Open(filepath.Join(root, "lint"), time.Now)
	}
	lister := newLister(r, loadDir)
	var loader typed.Loader = lister
	if store != nil && t.listCache {
		loader = typed.CachedList{List: lister, Store: store, Index: index}
	}
	defer memory.Tune(typedMinPercent, typedMaxPercent)()
	res, err := typed.Run(ctx, typed.Options{Dir: r.Root, Cwd: r.Cwd, Patterns: patternsOr(r.Patterns), Analyzers: as, Loader: loader, Store: store, DepStore: deps, Workers: r.Workers, Version: version(r.NoCache, index), Levers: t.levers, Budget: t.budget, Universe: st.universe, Settings: string(salt), Staticcheck: sc, Exports: exportsOf(r), NoTests: r.NoTests, SkipOnIllTyped: r.SkipOnIllTyped, Timed: r.Timed, CollectFixes: r.CollectFixes})
	if err != nil {
		return typedapi.Outcome{}, err
	}
	s := res.Stats
	out := typedapi.Outcome{Findings: res.Findings, Fixes: res.Fixes, PkgNames: res.PkgNames, FileHashes: res.FileHashes, Stats: typedapi.Stats{Packages: s.Packages, Roots: s.Roots, Checked: s.Checked, Hits: s.Hits, Prefilter: s.Prefilter, DepErrors: s.DepErrors, Facts: s.Facts, Skipped: s.Skipped, Exported: s.Exported}, Uncompiled: res.Uncompiled, Broken: res.Broken, BrokenDirs: res.BrokenDirs, Cut: res.Cut}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, e.Error())
		if ce, ok := errors.AsType[*gocritic.CheckerError](e); ok && r.Golangci {
			return typedapi.Outcome{}, runnerFailure("gocritic: " + ce.Err.Error())
		}
		if _, ok := errors.AsType[*typed.AnalyzerError](e); ok {
			out.AnalyzerErrors = append(out.AnalyzerErrors, e.Error())
			if out.Panic == nil {
				out.Panic, _ = errors.AsType[*typedapi.AnalyzerPanicError](e)
			}
		}
	}
	if res.CacheErr != nil {
		out.CacheErr = res.CacheErr.Error()
	}
	if remote.Store != nil && remote.Err() != nil {
		out.RemoteErr = remote.Err().Error()
	}
	return out, nil
}

func runnerFailure(detail string) error {
	return &typedapi.ExitError{Code: 3, Err: fmt.Errorf("level=warning msg=%q\nlevel=error msg=%q",
		"[runner] Can't run linter goanalysis_metalinter: "+detail,
		"Running error: can't run linter goanalysis_metalinter\n"+detail)}
}

func patternsOr(p []string) []string {
	if len(p) == 0 {
		return []string{"./..."}
	}
	return p
}

func environOr(environ []string) []string {
	if environ == nil {
		return os.Environ()
	}
	return environ
}

func remoteStore(spec string, environ []string) (cache.Store, error) {
	return cache.OpenRemote(spec, environOr(environ), cache.Context{Context: context.Background, Clock: time.Now})
}

// Serve answers typed requests on the unix socket sock, keeping the typed cache in memory, until idle passes without one
// or a request asks it to stop.
func (Host) Serve(sock string, idle time.Duration) error {
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return err
	}
	if c, err := new(net.Dialer).DialContext(context.Background(), "unix", sock); err == nil {
		_ = c.Close()
		return fmt.Errorf("a daemon already listens on %s", sock)
	}
	_ = os.Remove(sock)
	ln, err := new(net.ListenConfig).Listen(context.Background(), "unix", sock)
	if err != nil {
		return err
	}
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	mine, _ := os.Stat(sock)
	defer removeIfOurs(sock, mine)
	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse()}
	timer := time.AfterFunc(idle, func() { _ = ln.Close() })
	for {
		conn, err := ln.Accept()
		if err != nil {
			return nil
		}
		timer.Stop()
		if answer(conn, st) {
			return nil
		}
		timer.Reset(idle)
	}
}

func removeIfOurs(sock string, mine os.FileInfo) {
	if mine == nil {
		return
	}
	if now, err := os.Stat(sock); err == nil && os.SameFile(mine, now) {
		_ = os.Remove(sock)
	}
}

var requestTimeout = 5 * time.Second

func answer(conn net.Conn, st state) (stop bool) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(requestTimeout))
	stop, _ = typedapi.RespondContext(context.Background(), conn, conn, func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		return run(ctx, r, st)
	})
	return stop
}

func version(noCache bool, index *cache.Files) string {
	if noCache {
		return "no-cache"
	}
	return typedapi.BuildVersionWith(func() string {
		if index == nil {
			return ""
		}
		sum, err := cache.ExecutableSum(index)
		if err != nil {
			return ""
		}
		return fmt.Sprintf("exe-%x", sum)
	})
}

func exportsOf(r typedapi.Request) func() typed.ExportFiles {
	switch {
	case len(r.Exports) > 0:
		return func() typed.ExportFiles { return r.Exports }
	case r.LateExports != nil:
		return func() typed.ExportFiles { return r.LateExports() }
	}
	return nil
}
