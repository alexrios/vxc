package build

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/versatile-sh/vxc/test/recovery"
	"github.com/versatile-sh/vxc/test/sched"
)

const maxBackendConcurrency = 4

type closedError struct{}

func (closedError) Error() string { return "the batch is closed" }

var errClosed error = closedError{}

var incomplete = []string{"bytes", "internal/poll", "net", "os", "runtime/metrics", "runtime/pprof", "runtime/trace", "sync", "syscall", "time"}

type schedBatch struct {
	work      string
	cancel    context.CancelFunc
	finished  chan struct{}
	nodes     map[string]*schedNode
	running   atomic.Int32
	budget    int
	c         compiler
	env       map[string]string
	dir       string
	tagFlag   string
	cover     *Cover
	coverDeps []string
	overlay   Instrument
	std       *stdMemo

	exportOnce sync.Once
	exports    map[string]listed
	exportErr  error
}

type schedNode struct {
	pkg      *Node
	exported bool
	root     bool
	recalled bool
	done     chan struct{}
	once     sync.Once
	out      string
	err      error
}

func (n *schedNode) settle(out string, err error) {
	n.once.Do(func() {
		n.out, n.err = out, err
		close(n.done)
	})
}

func (s *schedBatch) export(path string) string {
	n, ok := s.nodes[path]
	if !ok {
		return ""
	}
	<-n.done
	if n.err != nil {
		return ""
	}
	return n.out
}

// Close stops the dependency compiles still running and removes their archives; a batch go listed has nothing to stop.
func (b *Batch) Close() {
	if b == nil || b.sched == nil {
		return
	}
	b.sched.cancel()
	<-b.sched.finished
	b.vetOnce.Do(func() { b.vetErr = errClosed })
	b.sched.saveStdVet(b.vetter)
	_ = os.RemoveAll(b.sched.work)
}

func scheduledBlocker(in Instrument, pkgs []Package, graphLoaded bool) string {
	switch {
	case in.Cover != nil && !graphLoaded:
		return "coverage without a loaded graph"
	case in.Fuzz:
		return "fuzzing"
	case in.Race:
		return "-race"
	case in.Trimpath:
		return "-trimpath"
	case len(in.Gcflags) > 0 || len(in.Asmflags) > 0:
		return "-gcflags or -asmflags"
	}
	for _, p := range pkgs {
		if in.pgoActive(p.Dir) {
			return "profile-guided optimization"
		}
	}
	return ""
}

func unsupported(format string, args ...any) error {
	return fmt.Errorf("%w: scheduled build: %s", ErrUnsupported, fmt.Sprintf(format, args...))
}

// ResolveScheduled loads the package graph with go list and no build, then compiles every dependency itself as soon as its imports exist,
// longest path first, so that each test binary links the moment its own inputs are ready. A graph it cannot build yet returns ErrUnsupported with the reason.
func ResolveScheduled(ctx context.Context, dir string, env []string, in Instrument, pkgs []Package, objs *Objects) (*Batch, error) {
	return ResolveScheduledFrom(ctx, dir, env, in, pkgs, objs, nil)
}

// ResolveScheduledFrom is ResolveScheduled over a Source that already holds the graph and the go env values; nil src runs go env and go list.
func ResolveScheduledFrom(ctx context.Context, dir string, env []string, in Instrument, pkgs []Package, objs *Objects, src *Source) (*Batch, error) {
	if reason := scheduledBlocker(in, pkgs, src != nil); reason != "" {
		return nil, unsupported("%s", reason)
	}
	var vals map[string]string
	var g *Graph
	if src != nil {
		vals, g = src.Env, src.Graph
	} else {
		var err error
		if vals, err = goEnv(ctx, dir, env, toolEnv...); err != nil {
			return nil, err
		}
	}
	b := &Batch{env: vals, deps: map[string]listed{}}
	b.tests = func() (map[string]listed, error) { return b.deps, nil }
	tested := make([]string, len(pkgs))
	for i, p := range pkgs {
		tested[i] = p.ImportPath
	}
	if len(tested) == 0 {
		return b, nil
	}
	if g == nil {
		flags, err := in.listFlags(vals["GOOS"], vals["GOARCH"], dir)
		if err != nil {
			return nil, err
		}
		if g, err = LoadGraph(ctx, dir, env, flags, tested); err != nil {
			return nil, err
		}
	}
	nodes, err := schedulable(g, tested, in)
	if err != nil {
		return nil, err
	}
	b.graph = g
	for _, id := range g.Order() {
		n := g.nodes[id]
		l := n.listed
		if isTestMain(id) {
			l.GoFiles = nil
		}
		b.deps[id] = l
	}
	parent := os.TempDir()
	if objs != nil {
		parent = objs.Dir()
		if err := os.MkdirAll(parent, 0o750); err != nil {
			return nil, err
		}
	}
	work, err := os.MkdirTemp(parent, workPrefix)
	if err != nil {
		return nil, err
	}
	run, cancel := context.WithCancel(ctx)
	s := &schedBatch{work: work, cancel: cancel, finished: make(chan struct{}), nodes: nodes, budget: max(1, runtime.GOMAXPROCS(0)), env: vals, dir: dir, tagFlag: in.tagFlag(), cover: in.Cover, coverDeps: coverClosure(nodes, in), overlay: Instrument{Overlay: in.Overlay}}
	s.c = compiler{coverTool: filepath.Join(vals["GOTOOLDIR"], "cover"), tools: vals["GOTOOLDIR"], work: work, env: env, flags: in.compileFlags(), tags: in.FileTags(), objs: objs}
	b.sched = s
	remember := false
	if m := s.openStdMemo(ctx, in); m != nil {
		s.std = m
		remember = !m.recall(s)
	}
	recovery.Go(run, func() { s.start(run, g, remember, in) })
	if err := b.adoptCompiled(run, s); err != nil {
		b.Close()
		return nil, err
	}
	b.prefetchVet(ctx, in, env, pkgs)
	return b, nil
}

func schedulable(g *Graph, tested []string, in Instrument) (map[string]*schedNode, error) {
	roots := slices.Concat([]string{"os", "reflect", "testing", "testing/internal/testdeps"}, in.roots())
	for _, t := range tested {
		roots = append(roots, testedImports(g, t)...)
	}
	nodes := map[string]*schedNode{}
	todo := slices.Clone(roots)
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if _, seen := nodes[id]; seen || id == "C" {
			continue
		}
		n, ok := g.nodes[id]
		switch {
		case !ok:
			return nil, unsupported("%s was not reported by go list", id)
		case n.Error != nil:
			return nil, unsupported("package %s: %s", id, strings.TrimSpace(n.Error.Err))
		case len(n.EmbedFiles) > 0 && len(in.Overlay) > 0:
			return nil, unsupported("-overlay with embedded files in the closure (%s)", id)
		case len(n.CgoFiles)+len(n.CFiles)+len(n.CXXFiles)+len(n.SysoFiles) > 0 && strings.Contains(id, " ["):
			return nil, unsupported("cgo or C sources in a test variant (%s)", id)
		}
		nodes[id] = &schedNode{pkg: n, done: make(chan struct{}), exported: len(n.CgoFiles)+len(n.CFiles)+len(n.CXXFiles)+len(n.SysoFiles) > 0}
		todo = append(todo, n.Imports...)
		todo = append(todo, cgoImplied(g, n)...)
	}
	for id, n := range nodes {
		if n.exported && len(n.pkg.CgoFiles)+len(n.pkg.CFiles)+len(n.pkg.CXXFiles)+len(n.pkg.SysoFiles) > 0 {
			n.root = true
			markClosure(nodes, id)
		}
	}
	return nodes, nil
}

func testedImports(g *Graph, tested string) []string {
	suffix := " [" + tested + ".test]"
	var out []string
	if _, variant := g.nodes[tested+suffix]; !variant {
		out = append(out, tested)
	}
	seen := map[string]bool{}
	todo := []string{tested + suffix, tested + "_test" + suffix, tested + ".test"}
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n, ok := g.nodes[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		for _, imp := range slices.Concat(n.Imports, cgoImplied(g, n)) {
			if strings.HasSuffix(imp, suffix) {
				todo = append(todo, imp)
			} else {
				out = append(out, imp)
			}
		}
	}
	return out
}

func cgoImplied(g *Graph, n *Node) []string {
	if len(n.CgoFiles) == 0 {
		return nil
	}
	var out []string
	for _, imp := range []string{"runtime/cgo", "syscall"} {
		if _, ok := g.nodes[imp]; ok && imp != n.ImportPath && slices.Contains(n.Deps, imp) {
			out = append(out, imp)
		}
	}
	return out
}

func markClosure(nodes map[string]*schedNode, id string) {
	for _, dep := range nodes[id].pkg.Deps {
		if d, ok := nodes[dep]; ok {
			d.exported = true
		}
	}
}

func (s *schedBatch) start(ctx context.Context, g *Graph, remember bool, in Instrument) {
	defer close(s.finished)
	tasks := make([]sched.Task, 0, len(s.nodes))
	for _, id := range g.Order() {
		n, ok := s.nodes[id]
		if !ok || n.recalled {
			continue
		}
		if id == "unsafe" {
			n.settle("", nil)
			continue
		}
		var deps []string
		for _, imp := range n.pkg.Imports {
			if imp != "unsafe" && !n.exported && !s.nodes[imp].recalled {
				deps = append(deps, imp)
			}
		}
		if s.covered(n.pkg) {
			for _, id := range s.coverDeps {
				if !s.nodes[id].recalled {
					deps = append(deps, id)
				}
			}
		}
		tasks = append(tasks, sched.Task{ID: id, Deps: deps, Cost: sourceBytes(n.pkg), Weight: 1, Run: func(ctx context.Context) error {
			out, err := s.obtain(ctx, n)
			n.settle(out, err)
			return err
		}})
	}
	_, _ = sched.Run(ctx, tasks, s.budget)
	for _, n := range s.nodes {
		n.settle("", errors.New("skipped: a dependency did not build"))
	}
	if remember && ctx.Err() == nil {
		s.std.save(ctx, s, in)
	}
}

func (b *Batch) adoptCompiled(ctx context.Context, s *schedBatch) error {
	if !slices.ContainsFunc(slices.Collect(maps.Values(s.nodes)), func(n *schedNode) bool { return n.exported }) {
		return nil
	}
	exports, err := s.exported(ctx)
	if err != nil {
		return err
	}
	for id, l := range exports {
		d := b.deps[id]
		d.CompiledGoFiles = l.CompiledGoFiles
		b.deps[id] = d
	}
	return nil
}

func (c *Cover) selects(importPath string) bool {
	return c != nil && len(c.Patterns) > 0 && slices.Contains(c.Selected, importPath)
}

func (s *schedBatch) covered(n *Node) bool {
	return !n.Standard && s.cover.selects(n.ImportPath)
}

func coverClosure(nodes map[string]*schedNode, in Instrument) []string {
	seen := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		if seen[id] || id == "unsafe" || id == "C" {
			return
		}
		n, ok := nodes[id]
		if !ok {
			return
		}
		seen[id] = true
		for _, imp := range n.pkg.Imports {
			visit(imp)
		}
	}
	if in.Cover == nil {
		return nil
	}
	for _, r := range in.roots() {
		visit(r)
	}
	return slices.Sorted(maps.Keys(seen))
}

func (s *schedBatch) obtain(ctx context.Context, n *schedNode) (string, error) {
	if !n.exported {
		return s.compile(ctx, n.pkg)
	}
	exports, err := s.exported(ctx)
	if err != nil {
		return "", err
	}
	if out := exports[n.pkg.ImportPath].Export; out != "" {
		return out, nil
	}
	return "", unsupported("go list reported no export data for %s", n.pkg.ImportPath)
}

func (s *schedBatch) exported(ctx context.Context) (map[string]listed, error) {
	s.exportOnce.Do(func() { s.exports, s.exportErr = s.listExports(ctx) })
	return s.exports, s.exportErr
}

func (s *schedBatch) listExports(ctx context.Context) (map[string]listed, error) {
	var ids []string
	for id, n := range s.nodes {
		if n.root {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	all, err := list(ctx, s.dir, s.c.env, "ImportPath,Export,Error,CompiledGoFiles", slices.Concat([]string{"-export", "-deps", s.tagFlag}, ids))
	if err != nil {
		return nil, err
	}
	out := make(map[string]listed, len(all))
	for _, l := range all {
		if l.Error != nil {
			return nil, unsupported("go list -export %s: %s", l.ImportPath, strings.TrimSpace(l.Error.Err))
		}
		out[l.ImportPath] = l
	}
	return out, nil
}

func sourceBytes(n *Node) float64 {
	var total int64
	for _, f := range slices.Concat(n.GoFiles, n.SFiles) {
		if info, err := os.Stat(filepath.Join(n.Dir, f)); err == nil {
			total += info.Size()
		}
	}
	return float64(total)
}

func (s *schedBatch) concurrency() int {
	running := int(s.running.Load())
	return min(maxBackendConcurrency, max(1, s.budget/max(1, running)))
}

func moduleGoVersion(raw json.RawMessage) string {
	var m struct{ GoVersion string }
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return cmp.Or(m.GoVersion, "1.16")
}

func nodeLang(n *Node) string {
	if n.Standard {
		return ""
	}
	return lang(n.goVersion())
}

func (s *schedBatch) compile(ctx context.Context, n *Node) (string, error) {
	c := s.c
	cfg := importcfg{}
	for _, imp := range n.Imports {
		if imp != "unsafe" {
			cfg[imp] = s.nodes[imp].out
		}
	}
	covered := s.covered(n)
	if covered {
		for _, id := range s.coverDeps {
			if d := s.nodes[id]; d != nil && d.out != "" {
				cfg[id] = d.out
			}
		}
	}
	name := strings.NewReplacer("/", "_", ".", "_").Replace(n.ImportPath)
	out := filepath.Join(s.work, name+".a")
	cf := filepath.Join(s.work, name+".importcfg")
	var mapped []string
	for raw, final := range n.ImportMap {
		if raw != final {
			mapped = append(mapped, "importmap "+raw+"="+final+"\n")
		}
	}
	slices.Sort(mapped)
	if err := cfg.write(cf, mapped...); err != nil {
		return "", err
	}
	u := asmUnit{pkg: n.ImportPath, dir: n.Dir, obj: filepath.Join(s.work, name+".obj"), sfiles: n.SFiles, tags: c.tags, std: n.Standard}
	args := []string{"-p", n.ImportPath}
	if n.Standard {
		args = append(args, "-std")
	}
	if l := nodeLang(n); l != "" {
		args = append(args, "-lang="+l)
	}
	if u.complete() && (!n.Standard || !slices.Contains(incomplete, n.ImportPath)) {
		args = append(args, "-complete")
	}
	args = append(args, "-nolocalimports", "-pack")
	args = slices.Concat(args, c.flags)
	files, origin, err := s.overlay.overlayFiles(n.Dir, n.GoFiles)
	if err != nil {
		return "", err
	}
	c.origin = origin
	keyArgs := slices.Concat(args, mapped, []string{"-trimpath", c.trimpath(n.ImportPath, "$WORK")})
	keyFiles := files
	if len(n.SFiles) > 0 && c.objs != nil {
		id, err := c.objs.toolID(ctx, c.tools, "asm", c.env)
		if err != nil {
			return "", err
		}
		keyArgs = append(keyArgs, "asm="+id)
		keyFiles = slices.Concat(files, abs(n.Dir, n.SFiles), abs(n.Dir, n.HFiles))
	}
	if covered {
		id, err := c.objs.toolID(ctx, c.tools, "cover", c.env)
		if err != nil {
			return "", err
		}
		keyArgs = append(keyArgs, "cover="+s.cover.Mode+":"+id)
	}
	embedFlags, embedKey, embedFiles, err := s.embedded(n, name)
	if err != nil {
		return "", err
	}
	keyArgs, keyFiles = append(keyArgs, embedKey...), slices.Concat(keyFiles, embedFiles)
	hit, keep := c.cached(ctx, n.ImportPath, cfg, keyArgs, keyFiles, out)
	if hit {
		return out, nil
	}
	if covered {
		var coveragecfg string
		var err error
		if files, coveragecfg, err = c.cover(ctx, "dep-"+name, n.ImportPath, n.Name, modulePath(n), s.cover.Mode, files); err != nil {
			return "", err
		}
		args = append(args, "-coveragecfg="+coveragecfg)
	}
	extra, err := c.prepareAsm(ctx, u, s.env)
	if err != nil {
		return "", err
	}
	args = slices.Concat(args, extra, embedFlags)
	s.running.Add(1)
	defer s.running.Add(-1)
	if k := s.concurrency(); k > 1 {
		args = append(args, "-c="+strconv.Itoa(k))
	}
	if err := c.run(ctx, n.ImportPath, "compile", slices.Concat([]string{"-o", out, "-importcfg", cf, "-trimpath", c.trimpath(n.ImportPath, c.work)}, args, files)); err != nil {
		return "", err
	}
	if err := c.finishAsm(ctx, u, s.env, out); err != nil {
		return "", err
	}
	keep()
	return out, nil
}

func modulePath(n *Node) string {
	var m struct{ Path string }
	if len(n.Module) > 0 && json.Unmarshal(n.Module, &m) == nil {
		return m.Path
	}
	return ""
}

func (in Instrument) pgoActive(dir string) bool {
	switch in.PGO {
	case "off":
		return false
	case "":
		return exists(filepath.Join(dir, "default.pgo"))
	}
	return true
}
