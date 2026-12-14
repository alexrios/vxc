// Package mutate finds weak test oracles by mutation: extreme (a function body replaced by a zero-value return) and the expression
// operators cond, boundary, arith and logic. All mutants of a module share one overlay, and each mutant is checked only by the tests, of any package, that cover it.
package mutate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/clock"
	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	defaultTimeoutFactor = 10
	defaultMinTimeout    = 500 * time.Millisecond
	baselineTimeout      = 10 * time.Minute
)

// Recheck modes: all and targeted are verdict-exact; kills and off are faster but not.
const (
	// VerdictExact runs random or time-based tests with votes and marks a mutant nondeterministic only when its outcome flips.
	VerdictExact = "exact"
	// VerdictVotes runs those tests with votes and reports a flipping mutant as unstable.
	VerdictVotes = "votes"
)

const (
	// RecheckAll re-runs every kill and survivor.
	RecheckAll = "all"
	// RecheckTargeted re-runs every kill and the survivors of nondeterministic tests.
	RecheckTargeted = "targeted"
	// RecheckKills re-runs kills only.
	RecheckKills = "kills"
	// RecheckOff does not re-run.
	RecheckOff = "off"
)

// Options configure one mutation run.
type Options struct {
	Root             string
	Jobs             int
	JobsAuto         bool
	Matrix           bool
	Recheck          string
	Verdict          string
	Selection        string
	TimeoutFactor    float64
	MinTimeout       time.Duration
	MaxTimeout       time.Duration
	MemoryLimit      int64
	Keep             bool
	Env              []string
	Clock            clock.Clock
	Host             hostenv.Env
	Since            string
	CacheDir         string
	Prune            bool
	PinHistory       int
	Oracle           int
	Scope            string
	Operators        string
	Arid             bool
	Serial           bool
	EachBuild        bool
	OneBuild         bool
	Tags             string
	TypeLoader       string
	OverlapPrep      bool
	Builder          string
	Setup            string
	UnsafeInPlace    bool
	Budget           time.Duration
	ListOnly         bool
	Enumerate        bool
	EmitDir          string
	VerifyStandalone bool
	ConfirmSurvivors bool
	Only             map[string]bool
	Deadline         time.Time
	Log              io.Writer
	Progress         io.Writer
	ProgressEvery    time.Duration
	AutoBudget       time.Duration
	AutoBudgetOver   int
	prog             *progress
	auto             *autoBudget
	ops              engine.OpSet
}

func (o Options) tagArgs(flags ...string) []string {
	if o.Tags == "" {
		return flags
	}
	return append([]string{"-tags", o.Tags}, flags...)
}

// Type loaders: how the types of a package's dependencies are found.
const (
	// TypeLoaderGo reads the export data go list -export compiles.
	TypeLoaderGo = "go"
	// TypeLoaderVxc type-checks the dependencies from source without compiling them.
	TypeLoaderVxc = "vxc"
)

func (o Options) sourceLoader() bool { return o.TypeLoader == TypeLoaderVxc }

func (o Options) goArgs(sub string, args ...string) []string {
	return append(append([]string{sub}, o.tagArgs()...), args...)
}

// ErrOneBuildUnsupported reports that the Go cover tool reads the original source and ignores the -overlay replacement, so one build cannot carry both the rewrite and the coverage.
var ErrOneBuildUnsupported = errors.New("one-build: the go cover tool ignores the -overlay replacement, so the single build would cover and run the unmutated source; use the default two builds")

// Run mutates every module of pkgs one after another and returns the mutants, tests and deletion candidates found.
// Scope "module" (the default) checks a function against the tests of every selected package of its module, "package" against its own only.
func Run(ctx context.Context, opts Options, pkgs []golist.Package) (*report.Mutation, error) {
	opts, err := normalize(opts)
	if err != nil {
		return nil, err
	}
	if opts.OneBuild && opts.Selection == "cover" {
		return nil, ErrOneBuildUnsupported
	}
	ctx = hostenv.With(clock.With(ctx, opts.Clock), opts.Host)
	opts.prog = newProgress(opts)
	opts.auto = newAutoBudget(opts)
	defer opts.prog.ticker(ctx, opts.ProgressEvery)()
	opts.prog.enter("rewrite", "packages", len(pkgs))
	if err := runSetup(ctx, opts); err != nil {
		if ctx.Err() != nil {
			out := newMutation(opts)
			markUnrun(out, opts.Budget, 0, true)
			return out, nil
		}
		return nil, err
	}
	ctx, closeSandbox, err := withSandbox(ctx, opts.Root, opts.UnsafeInPlace, func(msg string) {
		if opts.Log != nil {
			fmt.Fprintln(opts.Log, msg)
		}
	})
	if err != nil {
		return nil, err
	}
	defer closeSandbox()
	tmp, err := os.MkdirTemp("", "vxaudit-mutate-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	if !opts.Keep {
		defer os.RemoveAll(tmp)
	}
	out := newMutation(opts)
	if opts.Prune {
		out.Prune = &report.Prune{Kept: []report.TestRef{}, Removed: []report.TestRef{}, Proven: true, ReducedVerified: true, Operator: opts.Operators}
	}
	var changes changeSet
	if opts.Since != "" {
		if changes, err = gitChanges(ctx, opts.Root, opts.Since); err != nil {
			return nil, err
		}
		if len(changes) == 0 {
			fmt.Fprintln(opts.Log, noChangeNote(opts.Since))
		}
	}
	runs := make([]*pkgRun, len(pkgs))
	for i, pkg := range pkgs {
		runs[i] = &pkgRun{opts: opts, tmp: filepath.Join(tmp, fmt.Sprint(i)), pkg: pkg}
	}
	nextID := 1
	interrupted := false
	for gi, group := range groupRuns(opts, runs) {
		mr := &modRun{opts: opts, dir: filepath.Join(tmp, fmt.Sprintf("module-%d", gi)), pkgs: group, changes: changes, nextID: nextID, operator: opts.Operators}
		if err := mr.run(ctx); err != nil {
			if ctx.Err() == nil && (mr.ctx == nil || mr.ctx.Err() == nil) {
				return nil, err
			}
			interrupted = true
			break
		}
		nextID = mr.nextID
		out.Candidates = append(out.Candidates, mr.candidates...)
		mergePrune(out, mr.prune)
	}
	cut := 0
	for _, pr := range runs {
		if interrupted || ctx.Err() != nil {
			pr.markUncovered()
		}
		out.CacheHits += pr.cacheHits()
		out.Arid += pr.arid
		out.Dropped += pr.dropped
		out.DroppedAt = append(out.DroppedAt, pr.droppedAt...)
		cut += pr.cut
		if pr.result.Path != "" {
			out.Packages = append(out.Packages, pr.result)
		}
		out.Mutants = append(out.Mutants, pr.mutants...)
		out.Tests = append(out.Tests, pr.tests...)
	}
	opts = opts.auto.applyTo(opts)
	partial := interrupted || ctx.Err() != nil
	if opts.budgeted() || partial {
		markUnrun(out, opts.Budget, cut, partial)
	}
	if out.Partial() {
		out.Prune, out.Candidates = nil, []report.DeletionCandidate{}
	}
	out.NoVerdict = out.CountNoVerdict()
	if out.Prune != nil && !out.Prune.Proven {
		out.Candidates = []report.DeletionCandidate{}
	}
	sort.SliceStable(out.Candidates, func(i, j int) bool { return out.Candidates[i].WallMS > out.Candidates[j].WallMS })
	if opts.Oracle > 0 && !out.Partial() {
		if out.Oracle, err = runOracle(ctx, opts, pkgs, out, tmp); err != nil {
			return nil, err
		}
	}
	if opts.VerifyStandalone {
		verifyStandalone(ctx, opts, pkgs, out)
	}
	if opts.EmitDir != "" {
		if err := emitMutants(ctx, opts, pkgs, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func newMutation(opts Options) *report.Mutation {
	return &report.Mutation{
		Operator:   opts.Operators,
		Selection:  opts.Selection,
		Matrix:     opts.Matrix,
		Packages:   []report.PackageResult{},
		Mutants:    []report.Mutant{},
		Tests:      []report.TestResult{},
		Candidates: []report.DeletionCandidate{},
		Since:      opts.Since,
	}
}

func normalize(opts Options) (Options, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return opts, fmt.Errorf("root: %w", err)
	}
	opts.Root = root
	opts.Matrix = opts.Matrix || opts.Prune
	if opts.Recheck == "" {
		opts.Recheck = RecheckTargeted
	}
	if !opts.Prune {
		opts.PinHistory = 0
	}
	if opts.PinHistory < 0 {
		return opts, fmt.Errorf("pin history %d: want 0 or more", opts.PinHistory)
	}
	opts.Oracle = max(opts.Oracle, 0)
	if opts.Prune && opts.Selection == "all" {
		return opts, fmt.Errorf("prune needs selection cover: block coverage is measured per test")
	}
	if opts.ops, err = engine.ParseOperators(opts.Operators); err != nil {
		return opts, err
	}
	opts.Operators = opts.ops.Canonical()
	if opts.Jobs <= 0 {
		opts.Jobs, opts.JobsAuto = DefaultJobs(), true
	}
	if opts.TypeLoader == "" {
		opts.TypeLoader = TypeLoaderGo
	}
	if opts.TypeLoader != TypeLoaderGo && opts.TypeLoader != TypeLoaderVxc {
		return opts, fmt.Errorf("type loader %q: want go or vxc", opts.TypeLoader)
	}
	if opts.Builder == "" {
		opts.Builder = BuilderGo
	}
	if opts.Builder != BuilderGo && opts.Builder != BuilderNative {
		return opts, fmt.Errorf("builder %q: want go or native", opts.Builder)
	}
	if opts.Selection == "" {
		opts.Selection = "cover"
	}
	if opts.Selection != "cover" && opts.Selection != "all" {
		return opts, fmt.Errorf("selection %q: want cover or all", opts.Selection)
	}
	if opts.Scope == "" {
		opts.Scope = "module"
	}
	if opts.Scope != "module" && opts.Scope != "package" {
		return opts, fmt.Errorf("scope %q: want module or package", opts.Scope)
	}
	if opts.TimeoutFactor <= 0 {
		opts.TimeoutFactor = defaultTimeoutFactor
	}
	if opts.MinTimeout <= 0 {
		opts.MinTimeout = defaultMinTimeout
	}
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	return opts, nil
}

func runSetup(ctx context.Context, opts Options) error {
	if opts.Setup == "" {
		return nil
	}
	fmt.Fprintf(opts.Log, "setup: %s\n", opts.Setup)
	res := runCommand(ctx, opts.Root, childEnv(opts.Env), baselineTimeout, "sh", "-c", opts.Setup)
	opts.Log.Write(res.Out)
	if res.Err != nil {
		return fmt.Errorf("setup: %w", res.Err)
	}
	if res.Failed || res.TimedOut {
		return fmt.Errorf("setup failed: %s", engine.FirstErrorLine(res.Out))
	}
	return nil
}

// DefaultJobs is the ceiling of the automatic mutant parallelism: min(4, GOMAXPROCS). Auto lowers it so that jobs times the tests' own parallelism fit the CPUs.
// Above 1 every kill and timeout that shared the machine with another run is re-run alone, so verdicts differ from a serial run only inside the flaky residue.
func DefaultJobs() int {
	return max(1, min(4, runtime.GOMAXPROCS(0)))
}

// OnlyKey is the identity under which Options.Only selects a mutant.
func OnlyKey(file string, line, column int, operator string) string {
	return fmt.Sprintf("%s:%d:%d:%s", file, line, column, operator)
}

func (p *pkgRun) selected(i int) bool {
	if p.opts.Only == nil {
		return true
	}
	m := p.mutants[i]
	return p.opts.Only[OnlyKey(m.File, m.Line, m.Column, m.Operator)]
}

func noChangeNote(since string) string {
	return fmt.Sprintf("vxaudit: no .go file differs between the working tree and %s, so every package is skipped as unchanged; to mutate the whole tree run with -level standard, or name another revision with -since", since)
}
