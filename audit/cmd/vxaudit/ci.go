package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/ci"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
	"github.com/versatile-sh/vxc/audit/report"
)

type emitFlag []string

func (e *emitFlag) String() string { return strings.Join(*e, ",") }

func (e *emitFlag) Set(v string) error {
	if format, path, ok := strings.Cut(v, "="); !ok || format == "" || path == "" {
		return fmt.Errorf("-emit %q: want FORMAT=FILE", v)
	}
	*e = append(*e, v)
	return nil
}

type ciOptions struct {
	base      string
	retries   int
	full      bool
	vet       bool
	runner    string
	fast      bool
	linter    string
	lint      string
	testJobs  int
	emit      emitFlag
	replay    int
	runs      int
	mapEvery  int
	measure   string
	budget    float64
	budgetMin float64
	times     bool
	vxCache   string
	vxBin     string
	history   string
	forced    bool
}

func runCI(args []string, stdout, stderr io.Writer) int {
	var o options
	var c ciOptions
	fs := flag.NewFlagSet("ci", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bindFlags(fs, &o)
	fs.StringVar(&c.base, "base", "HEAD~1", "git ref the changes are measured from")
	fs.IntVar(&c.retries, "retries", 1, "extra runs of a failed test before it counts as failed")
	fs.BoolVar(&c.full, "full", false, "run the whole suite whatever the diff")
	fs.BoolVar(&c.fast, "fast", true, "run go test ./... straight away when the suite is too small for selection to pay or no run of it is recorded yet")
	fs.StringVar(&c.runner, "runner", "binaries", "how the tests run: binaries (content-addressed test binaries of its own) or gotest (go test -json)")
	fs.StringVar(&c.linter, "linter", "", "path of the vxlint executable that runs the vet checks (default: VXLINT, next to vxaudit, then PATH; go vet when none)")
	fs.StringVar(&c.lint, "lint", "", "full runs the whole vxlint ruleset as an extra report that does not fail the run")
	fs.BoolVar(&c.vet, "vet", true, "run the vet checks go test runs before the tests of a package")
	fs.IntVar(&c.testJobs, "test-jobs", 0, "packages tested in parallel (default: the CPU count)")
	fs.Var(&c.emit, "emit", "also write the report as FORMAT=FILE, repeatable: junit, sarif, md, ai, agent, json, html, pretty")
	fs.Float64Var(&c.budget, "test-budget", 2, "flag a passing test that ran this many times slower than its stored baseline, 0 to disable")
	fs.Float64Var(&c.budgetMin, "test-budget-min", 0.2, "and at least this many seconds slower")
	fs.BoolVar(&c.times, "update-times", false, "store the seconds of every passing test as the new baseline")
	fs.StringVar(&c.vxCache, "vxtest-cache", "", "vxtest result cache directory; whenever a vxtest binary is found vxtest runs the suite, falling back to go test when it fails (default: VXTEST_CACHE, then vxtest under the state directory)")
	fs.StringVar(&c.vxBin, "vxtest", "", "path of the vxtest executable (default: PATH); off keeps go test")
	fs.StringVar(&c.history, "shard-history", "", "with -shard: run history file the split is balanced by; every shard must read the same file (default: the cache of each machine)")
	fs.BoolVar(&c.forced, "forced", false, "with -replay: also measure a pass that never takes the fast path nor the whole-suite shortcut, so selection is checked on every commit")
	fs.IntVar(&c.replay, "replay", 0, "measure the CI pass against go test over the last N Go commits instead of running it")
	fs.IntVar(&c.runs, "runs", 3, "with -replay: timed runs per way of running the suite")
	fs.IntVar(&c.mapEvery, "map-every", 5, "with -replay: commits that share one recorded impact map")
	fs.StringVar(&c.measure, "measure-out", "", "with -replay: file the JSON measurement is written to")
	_ = fs.Set("mutate", "true")
	opts, err := finishFlags(fs, &o, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return fail(stderr, err)
	}
	set := setFlags(fs)
	dir, err := os.Getwd()
	if err != nil {
		return fail(stderr, fmt.Errorf("working directory: %w", err))
	}
	state := opts.cacheDir
	if !set["cache"] {
		state = ciStateDir(dir)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if c.replay > 0 {
		return replayCI(ctx, dir, opts.patterns, c, state, stdout, stderr)
	}
	spec, err := shardSpec(opts.shard, state, c.history)
	if err != nil {
		return fail(stderr, err)
	}
	ciOpts := ci.Options{Shard: spec, Dir: dir, Base: c.base, Patterns: opts.patterns, CacheDir: state, Jobs: c.testJobs, Retries: c.retries, Full: c.full, NoVet: !c.vet, GoTest: c.runner == "gotest", NoFast: !c.fast, Linter: cmp.Or(c.linter, os.Getenv("VXLINT")), VxtestCache: c.vxCache, VxtestBin: c.vxBin, Log: stderr, Now: time.Now}
	res, err := ci.Execute(ctx, ciOpts)
	if err != nil {
		return fail(stderr, err)
	}
	times, err := ci.LoadTimes(state)
	if err != nil {
		return fail(stderr, err)
	}
	if res.Packages == nil && (!res.Pass || opts.mutate && res.GoChanged() || c.budget > 0 && len(times) > 0 || c.lint == "full") {
		if res.Packages, err = ci.ListTested(ctx, ciOpts); err != nil {
			return fail(stderr, err)
		}
	}
	reported := time.Now()
	rep := ciReport(dir, opts, res)
	rep.Shard = res.Shard
	rep.Run.ReportMS = time.Since(reported).Milliseconds()
	dirs := packageDirs(res.Packages)
	rep.Findings = append(rep.Findings, ci.BudgetFindings(res, times, c.budget, c.budgetMin, dirs)...)
	if c.lint == "full" {
		if found, err := ci.LintFindings(ctx, ciOpts); err != nil {
			fmt.Fprintf(stderr, "vxaudit ci: -lint full skipped: %v\n", err)
		} else {
			rep.Findings = append(rep.Findings, found...)
		}
	}
	if opts.mutate && res.GoChanged() {
		pkgs := mutationPackages(dir, res)
		if spec.On() {
			var digest string
			pkgs, digest = shardMutationPackages(pkgs, spec)
			res.Shard.MutateDigest = digest
		}
		if !res.Pass {
			rep.MutationBlocked = report.MutationBlockedByTests
		}
		if res.Pass {
			opts.since = c.base
			if !set["cache"] {
				opts.cacheDir = filepath.Join(state, "mutants")
			}
			if err := mutatePass(ctx, rep, dir, opts, pkgs); err != nil {
				return fail(stderr, err)
			}
		}
	}
	if rep.Mutation != nil {
		if added, err := ci.AddedTests(ctx, ciOpts, res.Packages); err == nil {
			rep.Findings = append(rep.Findings, ci.NewTestFindings(added, rep.Mutation, dirs)...)
		}
	}
	if c.times && res.Pass {
		if err := ci.SaveTimes(state, times, res); err != nil {
			return fail(stderr, err)
		}
	}
	rep.Summarize()
	verdict, err := judge(dir, opts, rep, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	if !res.Pass {
		verdict.Fail = true
		verdict.Reasons = append(verdict.Reasons, fmt.Sprintf("%d tests failed", res.Run.Failed))
	}
	if opts.deterministic {
		rep.ZeroTimings()
	}
	gate := gateOf(verdict)
	if err := emit(opts, rep, gate, stdout); err != nil {
		return fail(stderr, err)
	}
	if err := emitExtra(c.emit, opts, rep, gate); err != nil {
		return fail(stderr, err)
	}
	if !verdict.Fail {
		return 0
	}
	printReasons(opts, verdict, stderr)
	return 1
}

func shardSpec(flag, state, history string) (ci.ShardSpec, error) {
	if flag == "" {
		return ci.ShardSpec{}, nil
	}
	index, count, err := ci.ParseShard(flag)
	if err != nil {
		return ci.ShardSpec{}, err
	}
	cost, err := ci.LoadCosts(state, history)
	if err != nil {
		return ci.ShardSpec{}, err
	}
	return ci.ShardSpec{Index: index, Count: count, Cost: cost}, nil
}

func shardMutationPackages(pkgs []golist.Package, spec ci.ShardSpec) ([]golist.Package, string) {
	paths := make([]string, len(pkgs))
	for i, p := range pkgs {
		paths[i] = p.ImportPath
	}
	mine, digest := ci.ShardPackages(paths, spec)
	keep := map[string]bool{}
	for _, p := range mine {
		keep[p] = true
	}
	var out []golist.Package
	for _, p := range pkgs {
		if keep[p.ImportPath] {
			out = append(out, p)
		}
	}
	return out, digest
}

func ciStateDir(dir string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "vxaudit", "ci", ci.DirKey(dir))
}

func ciReport(root string, opts options, res *ci.Result) *report.Report {
	rep := &report.Report{Version: report.Version, Tool: "vxaudit", Root: root, Patterns: opts.patterns, Findings: res.Findings(res.Packages), Run: res.TestRun()}
	rep.Passes = append(rep.Passes,
		report.Pass{Name: "plan", WallMS: res.Plan.PlanMS, Items: len(res.Plan.Targets)},
		report.Pass{Name: "build", WallMS: res.Build.WallMS, Items: res.Build.Packages},
		report.Pass{Name: "test", WallMS: res.Run.WallMS, CPUMS: res.Run.CPUMS, Items: res.Run.Tests},
	)
	return rep
}

func mutationPackages(root string, res *ci.Result) []golist.Package {
	wanted := map[string]bool{}
	for _, t := range res.Plan.Targets {
		wanted[t.Package] = true
	}
	changed := map[string]bool{}
	for _, f := range res.Plan.Files {
		if strings.HasSuffix(f, ".go") {
			changed[filepath.Join(root, filepath.Dir(f))] = true
		}
	}
	var out []golist.Package
	for _, p := range res.Packages {
		if wanted[p.ImportPath] || changed[p.Dir] {
			out = append(out, p)
		}
	}
	return out
}

func emitExtra(specs []string, opts options, rep *report.Report, gate *report.Gate) (err error) {
	for _, spec := range specs {
		format, path, _ := strings.Cut(spec, "=")
		if format == "text" {
			format = "pretty"
		}
		if err := writeExtra(format, path, opts, rep, gate); err != nil {
			return err
		}
	}
	return nil
}

func writeExtra(format, path string, opts options, rep *report.Report, gate *report.Gate) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return writeReport(f, rep, format, gate, report.RenderOptions{Detail: opts.detail})
}

func replayCI(ctx context.Context, dir string, patterns []string, c ciOptions, state string, stdout, stderr io.Writer) int {
	runner := replayRunner(patterns, c, false, stderr)
	var forced selecttest.CIRunner
	if c.forced {
		forced = replayRunner(patterns, c, true, stderr)
	}
	m, err := selecttest.Measure(ctx, dir, selecttest.MeasureOptions{
		Commits: c.replay, Runs: c.runs, MapEvery: c.mapEvery, Patterns: patterns, Log: stderr, CI: runner, CIForced: forced, OnlyCI: true,
		Progress: func(m selecttest.Measurement) { _ = writeMeasurement(c.measure, m) },
	})
	if err != nil {
		return fail(stderr, err)
	}
	if err := writeMeasurement(c.measure, m); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprint(stdout, ci.SummarizeReplay(filepath.Base(dir), m))
	return 0
}

func replayRunner(patterns []string, c ciOptions, force bool, log io.Writer) selecttest.CIRunner {
	return func(ctx context.Context, dir, cache, mapPath, base string) selecttest.CIOutcome {
		state := filepath.Dir(mapPath)
		origin := state
		if cache != "" {
			scratch := state + ".run"
			_ = os.RemoveAll(scratch)
			if err := exec.CommandContext(ctx, "cp", "-al", state, scratch).Run(); err != nil {
				return selecttest.CIOutcome{Failed: []selecttest.FailedTest{{Package: "vxaudit ci: snapshot state: " + err.Error()}}}
			}
			defer os.RemoveAll(scratch)
			state = scratch
		}
		opts := ci.Options{Force: force, Dir: dir, Base: base, Patterns: patterns, CacheDir: state, Retries: c.retries, GoTest: c.runner == "gotest", VxtestCache: c.vxCache, VxtestBin: c.vxBin, Log: log, Now: time.Now}
		if cache != "" {
			opts.Env = append(os.Environ(), "GOCACHE="+cache)
		}
		res, err := ci.Execute(ctx, opts)
		if state != origin {
			for _, name := range []string{"fast.json", "setup.json"} {
				if data, rerr := os.ReadFile(filepath.Join(state, name)); rerr == nil {
					_ = os.WriteFile(filepath.Join(origin, name), data, 0o644)
				}
			}
		}
		if err != nil {
			return selecttest.CIOutcome{Failed: []selecttest.FailedTest{{Package: "vxaudit ci: " + err.Error()}}}
		}
		out := selecttest.CIOutcome{MS: res.Wall, Stage: selecttest.CIStage{Mode: stageMode(res), PlanMS: res.Plan.PlanMS, BuildMS: res.Build.WallMS, KeyMS: res.Build.KeyMS, RunMS: res.Run.WallMS, VetMS: res.Run.VetMS}}
		for _, p := range res.Run.Packages {
			if !p.Failed {
				continue
			}
			out.Failed = append(out.Failed, selecttest.FailedTest{Package: p.Package})
			for _, t := range p.Tests {
				if t.Status == ci.StatusFail {
					out.Failed = append(out.Failed, selecttest.FailedTest{Package: p.Package, Name: t.Name})
				}
			}
		}
		return out
	}
}

func packageDirs(pkgs []golist.Package) map[string]string {
	dirs := map[string]string{}
	for _, p := range pkgs {
		dirs[p.ImportPath] = p.Dir
	}
	return dirs
}

func stageMode(res *ci.Result) string {
	mode := string(res.Plan.Mode)
	if res.Plan.Fast {
		mode += "/fast"
	}
	if res.Run.Runner == "vxtest" {
		mode += "/vxtest"
	}
	return mode
}
