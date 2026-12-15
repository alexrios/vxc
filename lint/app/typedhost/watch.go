package typedhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/dirwatch"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	maxWatchedRoots    = 4
	maxOutcomesPerRoot = 8
)

type daemonWatchCache struct {
	mu      sync.Mutex
	roots   map[string]*watchedRoot
	clock   uint64
	hits    int
	misses  int
	loads   int
	maxRoot int
}

type watchedRoot struct {
	root      string
	watcher   *dirwatch.Watcher
	extraDirs map[string]struct{}
	outcomes  map[[32]byte]typedapi.Outcome
	lastUsed  uint64
}

func newDaemonWatchCache() *daemonWatchCache {
	return &daemonWatchCache{
		roots:   make(map[string]*watchedRoot),
		maxRoot: maxWatchedRoots,
	}
}

func (c *daemonWatchCache) lookup(root string, fp [32]byte) (typedapi.Outcome, bool) {
	canon := canonicalDir(root)
	c.mu.Lock()
	defer c.mu.Unlock()
	wr := c.roots[canon]
	if wr == nil || wr.watcher == nil {
		c.misses++
		return typedapi.Outcome{}, false
	}
	if wr.watcher.Dirty() {
		c.misses++
		return typedapi.Outcome{}, false
	}
	out, ok := wr.outcomes[fp]
	if !ok {
		c.misses++
		return typedapi.Outcome{}, false
	}
	c.clock++
	wr.lastUsed = c.clock
	c.hits++
	return cloneOutcome(out), true
}

func (c *daemonWatchCache) armBeforeRun(root string, reqExtra []string) *dirwatch.Watcher {
	canon := canonicalDir(root)
	c.mu.Lock()
	defer c.mu.Unlock()

	c.clock++
	wr := c.roots[canon]
	if wr == nil {
		if len(c.roots) >= c.maxRoot {
			c.evictLRULocked()
		}
		wr = &watchedRoot{
			root:      canon,
			extraDirs: make(map[string]struct{}),
			outcomes:  make(map[[32]byte]typedapi.Outcome),
		}
		c.roots[canon] = wr
	}
	wr.lastUsed = c.clock

	needRebuild := wr.watcher == nil || wr.watcher.Dirty()
	for _, d := range reqExtra {
		cd := canonicalDir(d)
		if cd == "" {
			continue
		}
		if _, ok := wr.extraDirs[cd]; !ok {
			wr.extraDirs[cd] = struct{}{}
			if wr.watcher != nil && !wr.watcher.CoversDir(cd) {
				needRebuild = true
			}
		}
	}

	if !needRebuild {
		return wr.watcher
	}

	if wr.watcher != nil {
		_ = wr.watcher.Close()
		wr.watcher = nil
	}
	clear(wr.outcomes)

	extras := slices.Sorted(maps.Keys(wr.extraDirs))
	w, err := dirwatch.New(canon, dirwatch.Options{ExtraDirs: extras})
	if err != nil {
		return nil
	}
	wr.watcher = w
	return w
}

func (c *daemonWatchCache) addExtraDirs(root string, dirs []string) {
	if len(dirs) == 0 {
		return
	}
	canon := canonicalDir(root)
	c.mu.Lock()
	defer c.mu.Unlock()
	wr := c.roots[canon]
	if wr == nil {
		return
	}
	for _, d := range dirs {
		if cd := canonicalDir(d); cd != "" {
			wr.extraDirs[cd] = struct{}{}
		}
	}
}

func (c *daemonWatchCache) store(root string, armed *dirwatch.Watcher, fp [32]byte, out typedapi.Outcome) {
	if armed == nil || armed.Dirty() {
		return
	}
	canon := canonicalDir(root)
	c.mu.Lock()
	defer c.mu.Unlock()
	wr := c.roots[canon]
	if wr == nil || wr.watcher != armed {
		return
	}
	if len(wr.outcomes) >= maxOutcomesPerRoot {
		clear(wr.outcomes)
	}
	c.clock++
	wr.lastUsed = c.clock
	wr.outcomes[fp] = cloneOutcome(out)
}

func (c *daemonWatchCache) recordLoad() {
	c.mu.Lock()
	c.loads++
	c.mu.Unlock()
}

func (c *daemonWatchCache) evictLRULocked() {
	var oldestKey string
	var oldestTick uint64
	first := true
	for k, wr := range c.roots {
		if first || wr.lastUsed < oldestTick {
			oldestKey = k
			oldestTick = wr.lastUsed
			first = false
		}
	}
	if oldestKey == "" {
		return
	}
	if wr := c.roots[oldestKey]; wr != nil && wr.watcher != nil {
		_ = wr.watcher.Close()
		wr.watcher = nil
	}
	delete(c.roots, oldestKey)
}

func (c *daemonWatchCache) close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, wr := range c.roots {
		if wr != nil && wr.watcher != nil {
			_ = wr.watcher.Close()
			wr.watcher = nil
		}
		delete(c.roots, k)
	}
}

func (c *daemonWatchCache) activeFDs() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for _, wr := range c.roots {
		if wr != nil && wr.watcher != nil {
			total += wr.watcher.FDCount()
		}
	}
	return total
}

func isWatchEligible(r typedapi.Request, st state) bool {
	return st.watch != nil &&
		!r.NoCache &&
		r.Root != "" &&
		len(r.Exports) == 0 &&
		r.LateExports == nil &&
		!r.ExportsLate
}

func isCacheableOutcome(out typedapi.Outcome) bool {
	return len(out.Errors) == 0 &&
		len(out.AnalyzerErrors) == 0 &&
		out.Panic == nil &&
		out.CacheErr == "" &&
		out.RemoteErr == "" &&
		!out.Degraded() &&
		!out.Cut &&
		len(out.Broken) == 0
}

func requestExtraWatchDirs(r typedapi.Request) []string {
	var extra []string
	if r.Cwd != "" {
		extra = append(extra, r.Cwd)
	}
	for _, kv := range environOr(r.Environ) {
		if val, ok := strings.CutPrefix(kv, "GOWORK="); ok {
			if val != "" && val != "off" && val != "auto" {
				extra = append(extra, filepath.Dir(val))
			}
			break
		}
	}
	return extra
}

func requestFingerprint(r typedapi.Request, cacheRoot string, salt []byte) [32]byte {
	h := sha256.New()
	writeStr := func(s string) {
		var lenBuf [8]byte
		binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(s)))
		_, _ = h.Write(lenBuf[:])
		_, _ = h.Write([]byte(s))
	}
	writeBytes := func(b []byte) {
		var lenBuf [8]byte
		binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(b)))
		_, _ = h.Write(lenBuf[:])
		_, _ = h.Write(b)
	}
	writeSlice := func(ss []string) {
		var lenBuf [8]byte
		binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(ss)))
		_, _ = h.Write(lenBuf[:])
		for _, s := range ss {
			writeStr(s)
		}
	}
	writeBool := func(v bool) {
		if v {
			_, _ = h.Write([]byte{1})
		} else {
			_, _ = h.Write([]byte{0})
		}
	}

	writeStr(canonicalDir(r.Root))
	writeSlice(patternsOr(r.Patterns))
	writeStr(canonicalDir(r.Cwd))
	writeSlice(r.Names)
	writeSlice(r.Off)
	writeStr(r.Loader)
	writeStr(cacheRoot)
	writeSlice(r.Tags)
	writeSlice(environOr(r.Environ))
	writeStr(r.Remote)
	writeBool(r.RemoteReadOnly)
	writeBytes(salt)
	writeStr(r.Build)
	writeBool(r.NoTests)
	writeBool(r.Golangci)
	writeBool(r.SkipOnIllTyped)
	writeBool(r.Timed)
	writeBool(r.CollectFixes)

	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}

func cloneOutcome(o typedapi.Outcome) typedapi.Outcome {
	out := o
	out.Findings = slices.Clone(o.Findings)
	if o.Fixes != nil {
		out.Fixes = make([]port.FindingFix, len(o.Fixes))
		for i, ff := range o.Fixes {
			cf := port.FindingFix{Finding: ff.Finding}
			if ff.Fixes != nil {
				cf.Fixes = make([]port.SuggestedFix, len(ff.Fixes))
				for j, sf := range ff.Fixes {
					csf := port.SuggestedFix{Message: sf.Message}
					if sf.Edits != nil {
						csf.Edits = make([]port.TextEdit, len(sf.Edits))
						for k, ed := range sf.Edits {
							csf.Edits[k] = port.TextEdit{
								File:    ed.File,
								Start:   ed.Start,
								End:     ed.End,
								NewText: bytes.Clone(ed.NewText),
							}
						}
					}
					cf.Fixes[j] = csf
				}
			}
			out.Fixes[i] = cf
		}
	}
	if o.PkgNames != nil {
		out.PkgNames = make(map[string]map[string]string, len(o.PkgNames))
		for k, v := range o.PkgNames {
			out.PkgNames[k] = maps.Clone(v)
		}
	}
	out.FileHashes = maps.Clone(o.FileHashes)
	out.Errors = slices.Clone(o.Errors)
	out.Broken = slices.Clone(o.Broken)
	out.BrokenDirs = slices.Clone(o.BrokenDirs)
	out.AnalyzerErrors = slices.Clone(o.AnalyzerErrors)
	if o.Panic != nil {
		p := *o.Panic
		out.Panic = &p
	}
	return out
}

type watchLoadObserver struct {
	inner       typed.Loader
	lister      typed.Lister
	watch       *daemonWatchCache
	armed       *dirwatch.Watcher
	canonRoot   string
	missingDirs []string
}

func (o *watchLoadObserver) Load(ctx context.Context, dir string, patterns []string) (typed.Env, []*typed.Package, error) {
	o.watch.recordLoad()
	env, pkgs, err := o.inner.Load(ctx, dir, patterns)
	if err != nil {
		return env, pkgs, err
	}
	o.inspectPackages(env, pkgs)
	return env, pkgs, nil
}

func (o *watchLoadObserver) inspectPackages(env typed.Env, pkgs []*typed.Package) {
	goroot := canonicalDir(env.GOROOT)
	modCache := canonicalDir(env.ModCache)
	vendorDir := filepath.Join(o.canonRoot, "vendor")
	seen := make(map[string]struct{})
	for _, p := range pkgs {
		if p == nil || p.Standard || p.Dir == "" {
			continue
		}
		cd := canonicalDir(p.Dir)
		if cd == "" || o.armed.CoversDir(cd) {
			continue
		}
		if isUnderDir(cd, goroot) || isUnderDir(cd, modCache) || isUnderDir(cd, vendorDir) {
			continue
		}
		if _, dup := seen[cd]; dup {
			continue
		}
		seen[cd] = struct{}{}
		o.missingDirs = append(o.missingDirs, cd)
	}
}

func isUnderDir(path, base string) bool {
	if base == "" {
		return false
	}
	if path == base {
		return true
	}
	return strings.HasPrefix(path, base+string(filepath.Separator))
}

func (o *watchLoadObserver) Compile(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	if cc, ok := any(o.lister).(typed.Compiler); ok {
		return cc.Compile(ctx, dir, paths)
	}
	return nil, errors.New("the loader cannot run the cgo preprocessor")
}

func (o *watchLoadObserver) CompileWithoutTests(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	if cc, ok := any(o.lister).(interface {
		CompileWithoutTests(context.Context, string, []string) (map[string][]string, error)
	}); ok {
		return cc.CompileWithoutTests(ctx, dir, paths)
	}
	return o.Compile(ctx, dir, paths)
}

func (o *watchLoadObserver) ExportImports(ctx context.Context, dir string, paths []string) error {
	if ie, ok := any(o.lister).(interface {
		ExportImports(context.Context, string, []string) error
	}); ok {
		return ie.ExportImports(ctx, dir, paths)
	}
	return errors.New("the loader cannot export imports")
}

func (o *watchLoadObserver) CompileStandard(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error) {
	if sc, ok := any(o.lister).(interface {
		CompileStandard(context.Context, string, []string, bool) (map[string][]string, error)
	}); ok {
		return sc.CompileStandard(ctx, dir, paths, tests)
	}
	return o.Compile(ctx, dir, paths)
}
