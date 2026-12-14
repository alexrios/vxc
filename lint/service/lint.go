// Package service runs syntax rules over many files in parallel and returns findings in a fixed order.
package service

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/engine"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/golang/shallow"
	"github.com/versatile-sh/vxc/lint/internal/timing"

	vx "github.com/versatile-sh/vxc/parser/ast"
)

// Loader reads one file, returning false when it is excluded from the build.
type Loader func(path string) ([]byte, bool, error)

// BufLoader is a Loader that reads into the buffer a worker hands it, so one buffer serves every file of the worker.
type BufLoader func(path string, buf []byte) ([]byte, bool, error)

// Filter rewrites the findings of one file after every rule ran: it may drop findings, change their severity or add some.
// It runs on the worker's goroutine, so it must be safe for concurrent use.
type Filter func(f port.File, fset *token.FileSet, found []port.Finding) []port.Finding

// Options selects the rules, the loader, and the worker count of one run; Module maps a file to its import path.
// Filter, when set, post-processes each file's findings.
type Options struct {
	Rules   []port.SyntaxRule
	Load    Loader
	Workers int
	Module  golang.Module
	Filter  Filter
	// FailUnreadable makes a file without read permission an error. By default the loader silently skips such files.
	FailUnreadable bool
	// Physical reports the position in the file read; by default a //line directive moves the position, as in golangci-lint.
	Physical bool
	// LoadInto, when set, replaces Load and reads each file into the worker's buffer; the bytes are valid until the file is done.
	LoadInto BufLoader

	// Shallow skips the function bodies that no rule reads, when every rule is a port.BodyRule; findings do not change.
	Shallow bool
	// ParseAllBodies, with Shallow, parses every function body into the node store instead of only validating the bodies
	// no rule reads; a file off the store path gets go/parser's full tree.
	ParseAllBodies bool
	// FilterBodies tells which files Filter reads in full, the others may reach it with a nil AST; without it, a Filter
	// forces the full parse of every file.
	FilterBodies func(src []byte) bool
	// Cache, when set, replays the findings of a file whose key it holds and records those of every other file it reads.
	Cache *cache.Run
	// Judged, with Cache and Filter, makes the cache hold each file's findings before Filter and run Filter on a replay,
	// so every file reaches the nolint judgement.
	Judged bool
	// KeepGenerated runs every rule on a generated file too; by default a file whose header marks it generated, when
	// every rule is port.GeneratedSilent, no //nolint directive reads it and vxc_parser accepts it, gets no rule and no go/ast tree.
	KeepGenerated bool
	// ReportGenerated makes the rules check a generated file as any other, as golangci-lint's exclusions.generated: disable.
	ReportGenerated bool
	// Clock, when set, times every rule and phase into Result.Timings; files replayed from the cache run neither.
	Clock port.Clock
}

// Result is the sorted findings and errors of a run with the counts that explain them.
type Result struct {
	Findings []port.Finding
	Files    int
	Excluded int
	Bytes    int64
	Errors   []*FileError

	Shallow      int
	ShallowBytes int64
	Cached       int

	Generated      int
	GeneratedBytes int64
	Timings        []timing.Stat
}

// The kinds of Result.Timings: a rule counts each file it checked and each node it visited, a phase each file.
const (
	TimedRule  = "rule"
	TimedPhase = "phase"
)

// FileError is a file that failed to load or parse; Error is the underlying message.
type FileError struct {
	Path string
	Err  error
}

// Error returns the underlying message.
func (e *FileError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying error.
func (e *FileError) Unwrap() error { return e.Err }

type run struct {
	opts     Options
	cwd      string
	mu       sync.Mutex
	res      Result
	excluded atomic.Int64
	bytes    atomic.Int64
	shallow  bool
	store    bool

	shallowFiles atomic.Int64
	shallowBytes atomic.Int64
	cached       atomic.Int64
	workers      []*worker
	sorted       bool

	silent         bool
	pkgRules       []port.SyntaxRule
	refusers       []port.Refuser
	generated      atomic.Int64
	generatedBytes atomic.Int64
}

// Lint parses every file once, runs every rule on it, and returns the findings sorted by position.
func Lint(files []string, opts Options) Result {
	return LintFeed(func(emit func(string)) {
		for _, f := range files {
			emit(f)
		}
	}, opts)
}

// LintFeed is Lint for files that a producer finds while the workers already check the ones it emitted.
func LintFeed(feed func(emit func(path string)), opts Options) Result {
	if opts.Workers < 1 {
		opts.Workers = runtime.GOMAXPROCS(0)
	}
	r := &run{opts: opts, shallow: opts.Shallow && !opts.ParseAllBodies && allBodyRules(opts.Rules) && (opts.Filter == nil || opts.FilterBodies != nil)}
	r.silent = !opts.KeepGenerated && !opts.ReportGenerated && allSilent(opts.Rules)
	for _, rule := range opts.Rules {
		if _, ok := rule.(port.PackageRule); ok {
			r.pkgRules = append(r.pkgRules, rule)
		}
		if rf, ok := rule.(port.Refuser); ok {
			r.refusers = append(r.refusers, rf)
		}
	}
	r.store = opts.Shallow && allStoreRules(opts.Rules) && (opts.Filter == nil || opts.FilterBodies != nil)
	r.cwd, _ = os.Getwd()
	engine.RunFeed(func(emit func(string)) {
		feed(func(p string) {
			r.res.Files++
			emit(p)
		})
	}, opts.Workers, r.newWorker, r.file)
	r.res.Excluded = int(r.excluded.Load())
	r.res.Bytes = r.bytes.Load()
	r.res.Shallow, r.res.ShallowBytes = int(r.shallowFiles.Load()), r.shallowBytes.Load()
	r.res.Cached = int(r.cached.Load())
	r.res.Generated, r.res.GeneratedBytes = int(r.generated.Load()), r.generatedBytes.Load()
	r.res.Timings = r.timings()
	slices.SortFunc(r.res.Errors, func(a, b *FileError) int { return strings.Compare(a.Path, b.Path) })
	r.gather()
	if !r.sorted {
		port.SortFindings(r.res.Findings)
	}
	r.res.Findings = engine.OncePerPackage(r.res.Findings)
	return r.res
}

type worker struct {
	fset *token.FileSet

	pending     *vx.File
	pendingPath string
	store       *vx.File
	pickers     []shallow.BodyPicker
	tree        shallow.Tree
	sp          shallow.Parser
	res         shallow.Resolution
	lazy        bool
	buf         []byte

	chunks [][]port.Finding
	mixed  bool

	dispatch shallow.Dispatch
	clock    port.Clock
	times    timing.Table
	rules    map[string]*ruleState
}

type ruleState struct {
	visitor shallow.Visitor
	visit   func(vx.NodeID)
	rep     reporter
}

type reporter struct {
	w         *worker
	local     *[]port.Finding
	rule, pkg string
	fn        port.Report
}

func (r *reporter) report(pos token.Pos, format string, args ...any) {
	r.w.addFile()
	message := format
	if len(args) > 0 || strings.IndexByte(format, '%') >= 0 {
		message = fmt.Sprintf(format, args...)
	}
	*r.local = append(*r.local, port.Finding{Pos: r.w.fset.PositionFor(pos, false), Rule: r.rule, Message: message, Package: r.pkg})
}

func (w *worker) state(rule port.SyntaxRule, local *[]port.Finding) *ruleState {
	name := rule.Name()
	st := w.rules[name]
	if st == nil {
		st = &ruleState{rep: reporter{w: w, rule: name}}
		st.rep.fn = st.rep.report
		if nr, ok := rule.(shallow.NodeRule); ok {
			st.visitor = nr.Visitor()
			st.visit = w.timed(name, st.visitor.Visit)
		}
		if w.rules == nil {
			w.rules = map[string]*ruleState{}
		}
		w.rules[name] = st
	}
	st.rep.local = local
	return st
}

func (r *run) newWorker() *worker {
	w := &worker{fset: token.NewFileSet(), clock: r.opts.Clock}
	if r.opts.ReportGenerated {
		w.res.IgnoreGeneratedMarker()
	}
	r.mu.Lock()
	r.workers = append(r.workers, w)
	r.mu.Unlock()
	return w
}

func (r *run) timings() []timing.Stat {
	if r.opts.Clock == nil {
		return nil
	}
	tables := make([]*timing.Table, len(r.workers))
	for i, w := range r.workers {
		tables[i] = &w.times
	}
	return timing.Merge(tables...)
}

func (w *worker) addFile() {
	if w.pending != nil {
		w.pending.TokenFile(w.fset, w.pendingPath)
		w.pending = nil
	}
}

func (w *worker) mayHaveLineDirective(src []byte) bool {
	if w.store != nil {
		return len(w.store.LineDirs) > 0
	}
	return bytes.Contains(src, []byte("//line ")) || bytes.Contains(src, []byte("/*line "))
}

func (w *worker) start() time.Time {
	if w.clock == nil {
		return time.Time{}
	}
	return w.clock()
}

func (w *worker) stop(kind, name string, began time.Time) {
	if w.clock != nil {
		w.times.Get(kind, name).Add(w.clock().Sub(began))
	}
}

func (w *worker) timed(rule string, visit func(vx.NodeID)) func(vx.NodeID) {
	if w.clock == nil {
		return visit
	}
	t := w.times.Get(TimedRule, rule)
	return func(id vx.NodeID) {
		began := w.clock()
		visit(id)
		t.Add(w.clock().Sub(began))
	}
}

var (
	filesSeen    = debug.NewCounter("lint.files")
	cacheHits    = debug.NewCounter("lint.cache.hit")
	cacheMisses  = debug.NewCounter("lint.cache.miss")
	fromAST      = debug.NewCounter("lint.fromast")
	srcBytesMax  = debug.NewCounter("lint.src.bytes")
	storeNodes   = debug.NewCounter("lint.store.nodes")
	parseShallow = debug.NewSpan("lint.parse.shallow")
	parseFull    = debug.NewSpan("lint.parse.full")
)

func (r *run) file(w *worker, path string) {
	filesSeen.Add(1)
	c := r.opts.Cache
	var p cache.Probe
	if c != nil {
		p = c.Probe(path)
		if p.Known && !r.opts.Judged && r.replay(w, &p, path, nil) {
			return
		}
	}
	began := w.start()
	src, ok, err := r.load(w, path)
	w.stop(TimedPhase, "load", began)
	if err != nil {
		if !r.opts.FailUnreadable && errors.Is(err, fs.ErrPermission) {
			r.excluded.Add(1)
			return
		}
		r.fail(path, fmt.Errorf("%s: %w", path, err))
		return
	}
	cached := c != nil && src != nil
	if cached && (c.Read(&p, src) || r.opts.Judged) && r.replay(w, &p, path, src) {
		return
	}
	if !ok {
		r.excluded.Add(1)
		if cached {
			c.Put(&p, encode(outcome{excluded: true}))
		}
		return
	}
	cacheMisses.Add(1)
	srcBytesMax.Max(int64(len(src)))
	r.bytes.Add(int64(len(src)))
	in := r.input(path, src)
	for _, rf := range r.refusers {
		if err := rf.Refuse(in); err != nil {
			r.fail(path, err)
			return
		}
	}
	w.lazy = false
	w.fset, w.pending, w.store = token.NewFileSet(), nil, nil
	check := r.checkAST
	switch {
	case r.skipsGenerated(w, src):
		check = r.checkGenerated
	case r.store:
		check = r.checkStore
	}
	local, err := check(w, &in)
	if err != nil {
		r.fail(path, err)
		return
	}
	if cached && r.opts.Judged {
		c.Put(&p, encode(outcome{shallow: w.lazy, bytes: len(src), findings: local}))
	}
	local = r.filtered(w, &in, local)
	if cached && !r.opts.Judged {
		c.Put(&p, encode(outcome{shallow: w.lazy, bytes: len(src), findings: local}))
	}
	w.add(local)
}

func (r *run) input(path string, src []byte) port.File {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(r.cwd, abs)
	}
	rel, pkg := r.opts.Module.Place(abs)
	return port.File{Src: src, Test: strings.HasSuffix(path, "_test.go"), Path: path, PkgPath: pkg, Rel: rel, Module: r.opts.Module.Path}
}

func (r *run) filtered(w *worker, in *port.File, found []port.Finding) []port.Finding {
	if r.opts.Filter != nil {
		found = r.opts.Filter(*in, w.fset, found)
	}
	if !r.opts.Physical && len(found) > 0 && w.mayHaveLineDirective(in.Src) {
		found = directivePositions(w.fset, in.Path, found)
	}
	return found
}

func (r *run) judgeReplay(w *worker, path string, src []byte, found []port.Finding) {
	in := r.input(path, src)
	w.lazy = false
	w.fset, w.pending, w.store = token.NewFileSet(), nil, nil
	f, _, err := r.parse(w, &in)
	if err != nil {
		r.fail(path, err)
		return
	}
	in.AST = f
	w.add(r.filtered(w, &in, found))
}

func (r *run) load(w *worker, path string) ([]byte, bool, error) {
	if r.opts.LoadInto == nil {
		return r.opts.Load(path)
	}
	src, ok, err := r.opts.LoadInto(path, w.buf)
	switch {
	case cap(src) > keepBuffer:
		w.buf = nil
	case cap(src) > 0:
		w.buf = src[:0]
	}
	return src, ok, err
}

const keepBuffer = 1 << 20

func (r *run) replay(w *worker, p *cache.Probe, path string, src []byte) bool {
	v, ok := r.opts.Cache.Get(p)
	if !ok {
		return false
	}
	o, ok := decode(v)
	if !ok {
		return false
	}
	r.cached.Add(1)
	cacheHits.Add(1)
	if o.excluded {
		r.excluded.Add(1)
		return true
	}
	r.bytes.Add(int64(o.bytes))
	if o.shallow {
		r.shallowFiles.Add(1)
		r.shallowBytes.Add(int64(o.bytes))
	}
	if r.opts.Judged {
		r.judgeReplay(w, path, src, o.findings)
		return true
	}
	w.add(o.findings)
	return true
}

func (w *worker) add(found []port.Finding) {
	if len(found) == 0 {
		return
	}
	port.SortFindingsStable(found)
	name := found[0].Pos.Filename
	for i := range found {
		if found[i].Pos.Filename != name {
			w.mixed = true
			break
		}
	}
	w.chunks = append(w.chunks, found)
}

func (r *run) skipsGenerated(w *worker, src []byte) bool {
	return r.silent && golang.GeneratedHeader(src) && (r.opts.Filter == nil || r.opts.FilterBodies != nil && !r.opts.FilterBodies(src)) && w.sp.Valid(src)
}

func (r *run) checkGenerated(w *worker, in *port.File) ([]port.Finding, error) {
	r.generated.Add(1)
	r.generatedBytes.Add(int64(len(in.Src)))
	if len(r.pkgRules) == 0 {
		return nil, nil
	}
	began := w.start()
	f, err := parser.ParseFile(w.fset, in.Path, in.Src, parser.PackageClauseOnly|parser.SkipObjectResolution)
	w.stop(TimedPhase, "parse-generated", began)
	if err != nil {
		return nil, err
	}
	in.AST = f
	var local []port.Finding
	var tree *shallow.Tree
	for _, rule := range r.pkgRules {
		began := w.start()
		report := w.report(&local, rule.Name(), f.Name.Name)
		if sr, ok := rule.(shallow.PackageRule); ok {
			if tree == nil {
				t := shallow.FromHeader(*in)
				tree = &t
			}
			sr.CheckPackageStore(*tree, report)
		} else {
			rule.(port.PackageRule).CheckPackage(*in, report)
		}
		w.stop(TimedRule, rule.Name(), began)
	}
	return local, nil
}

func (r *run) gather() {
	var chunks [][]port.Finding
	n, mixed := 0, false
	for _, w := range r.workers {
		chunks = append(chunks, w.chunks...)
		mixed = mixed || w.mixed
	}
	for _, c := range chunks {
		n += len(c)
	}
	if n == 0 {
		return
	}
	r.sorted = !mixed
	if r.sorted {
		slices.SortFunc(chunks, func(a, b []port.Finding) int { return strings.Compare(a[0].Pos.Filename, b[0].Pos.Filename) })
		for i := 1; r.sorted && i < len(chunks); i++ {
			r.sorted = chunks[i-1][0].Pos.Filename != chunks[i][0].Pos.Filename
		}
	}
	r.res.Findings = make([]port.Finding, 0, n)
	for _, c := range chunks {
		r.res.Findings = append(r.res.Findings, c...)
	}
}

func (r *run) checkAST(w *worker, in *port.File) ([]port.Finding, error) {
	fromAST.Add(1)
	began := w.start()
	end := parseFull.Start()
	f, lazy, err := r.parse(w, in)
	end()
	w.stop(TimedPhase, "parse-ast", began)
	if err != nil {
		return nil, err
	}
	in.AST = f
	in.Generated = !r.opts.ReportGenerated && ast.IsGenerated(f)
	if lazy {
		r.countShallow(w, in)
	}
	var local []port.Finding
	r.astRules(w, *in, r.opts.Rules, &local)
	return local, nil
}

func (r *run) astRules(w *worker, in port.File, rules []port.SyntaxRule, local *[]port.Finding) {
	var t shallow.Tree
	built := false
	for _, rule := range rules {
		began := w.start()
		if sr, ok := rule.(shallow.Rule); ok {
			if !built {
				w.res.Reset()
				t, built = w.sp.FullTree(in, &w.res), true
			}
			sr.CheckStore(t, w.report(local, rule.Name(), ""))
			if pr, ok := rule.(shallow.PackageRule); ok {
				pr.CheckPackageStore(t, w.report(local, rule.Name(), in.AST.Name.Name))
			}
		} else {
			rule.Check(in, w.report(local, rule.Name(), ""))
			if pr, ok := rule.(port.PackageRule); ok {
				pr.CheckPackage(in, w.report(local, rule.Name(), in.AST.Name.Name))
			}
		}
		w.stop(TimedRule, rule.Name(), began)
	}
}

func (r *run) checkStore(w *worker, in *port.File) ([]port.Finding, error) {
	began := w.start()
	end := parseShallow.Start()
	s, ok := w.sp.Store(in.Src)
	end()
	w.stop(TimedPhase, "parse", began)
	if ok {
		storeNodes.Max(int64(s.Len()))
	}
	if !ok {
		return r.checkAST(w, in)
	}
	w.res.Reset()
	w.pending, w.pendingPath, w.store = s, in.Path, s
	t := shallow.NewTree(*in, s, token.Pos(w.fset.Base()), !w.sp.Lazy(), &w.res)
	var local []port.Finding
	rest := r.storeRules(w, t, r.opts.Rules, &local)
	filtered := r.opts.Filter != nil && r.opts.FilterBodies(in.Src)
	if len(rest) == 0 && !filtered {
		if w.sp.Lazy() {
			began := w.start()
			w.addFile()
			check, phase := w.sp.CheckBodies, "check-bodies"
			if r.opts.ParseAllBodies {
				check, phase = w.sp.ParseBodies, "parse-bodies"
			}
			err := check(w.fset, in.Path, in.Src)
			w.stop(TimedPhase, phase, began)
			if err != nil {
				return nil, err
			}
			if !r.opts.ParseAllBodies {
				r.countShallow(w, in)
			}
		}
		return local, nil
	}
	if !t.Full {
		began := w.start()
		w.addFile()
		err := r.parseBodies(w, t, rest, filtered, &local, in)
		w.stop(TimedPhase, "parse-bodies", began)
		if err != nil {
			return nil, err
		}
		w.res.Reset()
		t.Full = true
	}
	r.storeRules(w, t, rest, &local)
	if filtered {
		w.addFile()
		in.AST = w.sp.Convert(w.fset, in.Path)
	}
	return local, nil
}

func (r *run) parseBodies(w *worker, t shallow.Tree, rest []port.SyntaxRule, filtered bool, local *[]port.Finding, in *port.File) error {
	if filtered || r.opts.ParseAllBodies {
		return w.sp.ParseBodies(w.fset, in.Path, in.Src)
	}
	w.pickers = w.pickers[:0]
	for _, rule := range rest {
		bp, ok := w.state(rule, local).visitor.(shallow.BodyPicker)
		if !ok {
			return w.sp.ParseBodies(w.fset, in.Path, in.Src)
		}
		w.pickers = append(w.pickers, bp)
	}
	w.tree = t
	return w.sp.ParseBodiesIf(w.fset, in.Path, in.Src, w.wants)
}

func (w *worker) wants(open, close uint32) bool {
	for _, p := range w.pickers {
		if p.Wants(w.tree, open, close) {
			return true
		}
	}
	return false
}

func (r *run) storeRules(w *worker, t shallow.Tree, rules []port.SyntaxRule, local *[]port.Finding) []port.SyntaxRule {
	var rest []port.SyntaxRule
	defer w.dispatch.Run(t.Store)
	for _, rule := range rules {
		began := w.start()
		st := w.state(rule, local)
		if nr, ok := rule.(shallow.NodeRule); ok {
			if t.Full && !nr.Kinds().Intersects(t.Store.Seen) {
				w.stop(TimedRule, rule.Name(), began)
				continue
			}
			visit, done := st.visitor.Plan(t, st.rep.fn)
			switch {
			case !done:
				rest = append(rest, rule)
			case visit:
				w.dispatch.Add(nr.Kinds(), st.visit)
			}
		} else if !rule.(shallow.Rule).CheckStore(t, st.rep.fn) {
			rest = append(rest, rule)
		} else if pr, ok := rule.(shallow.PackageRule); ok {
			pr.CheckPackageStore(t, w.report(local, rule.Name(), t.PackageName()))
		}
		w.stop(TimedRule, rule.Name(), began)
	}
	return rest
}

func (r *run) countShallow(w *worker, in *port.File) {
	w.lazy = true
	r.shallowFiles.Add(1)
	r.shallowBytes.Add(int64(len(in.Src)))
}

func (w *worker) report(local *[]port.Finding, rule, pkg string) port.Report {
	r := &reporter{w: w, local: local, rule: rule, pkg: pkg}
	return r.report
}

func (r *run) parse(w *worker, in *port.File) (*ast.File, bool, error) {
	if !r.shallow {
		f, err := parser.ParseFile(w.fset, in.Path, in.Src, parser.ParseComments|parser.SkipObjectResolution)
		return f, false, err
	}
	if r.opts.Filter != nil && r.opts.FilterBodies(in.Src) {
		f, err := w.sp.Full(w.fset, in.Path, in.Src)
		return f, false, err
	}
	return w.sp.Parse(w.fset, in.Path, in.Src, func(f *ast.File) port.Need {
		in.AST = f
		return r.need(*in)
	})
}

func (r *run) need(in port.File) port.Need {
	var all port.Need
	for _, rule := range r.opts.Rules {
		n := rule.(port.BodyRule).Bodies(in)
		all.All = all.All || n.All
		all.Uses = append(all.Uses, n.Uses...)
		all.Literal = either(all.Literal, n.Literal)
	}
	return all
}

func either(a, b func([]byte) bool) func([]byte) bool {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return func(text []byte) bool { return a(text) || b(text) }
}

func allStoreRules(rules []port.SyntaxRule) bool {
	for _, rule := range rules {
		if _, ok := rule.(shallow.Rule); !ok {
			return false
		}
	}
	return true
}

func allSilent(rules []port.SyntaxRule) bool {
	for _, rule := range rules {
		if g, ok := rule.(port.GeneratedSilent); !ok || !g.SilentOnGenerated() {
			return false
		}
	}
	return true
}

func allBodyRules(rules []port.SyntaxRule) bool {
	for _, rule := range rules {
		if _, ok := rule.(port.BodyRule); !ok {
			return false
		}
	}
	return true
}

func (r *run) fail(path string, err error) {
	r.mu.Lock()
	r.res.Errors = append(r.res.Errors, &FileError{Path: path, Err: err})
	r.mu.Unlock()
}

func directivePositions(fset *token.FileSet, path string, found []port.Finding) []port.Finding {
	var tf *token.File
	fset.Iterate(func(f *token.File) bool {
		if f.Name() == path {
			tf = f
		}
		return tf == nil
	})
	if tf == nil {
		return found
	}
	out := slices.Clone(found)
	for i, f := range out {
		if f.Pos.Offset >= 0 && f.Pos.Offset <= tf.Size() {
			p := tf.PositionFor(tf.Pos(f.Pos.Offset), true)
			if !strings.HasSuffix(p.Filename, ".go") {
				continue
			}
			out[i].Pos.Filename, out[i].Pos.Line, out[i].Pos.Column = p.Filename, p.Line, p.Column
		}
	}
	return out
}
