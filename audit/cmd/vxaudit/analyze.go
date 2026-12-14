package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"github.com/versatile-sh/vxc/audit/internal/metrics"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
	"github.com/versatile-sh/vxc/audit/internal/owners"
	"github.com/versatile-sh/vxc/audit/internal/perf"
	"github.com/versatile-sh/vxc/audit/internal/scale"
	"github.com/versatile-sh/vxc/audit/internal/shard"
	"github.com/versatile-sh/vxc/audit/internal/smell"
	"github.com/versatile-sh/vxc/audit/report"
)

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return fail(stderr, err)
	}
	if opts.printConfig {
		writeEffective(stdout, opts.effective)
		return 0
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(stderr, fmt.Errorf("working directory: %w", err))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if opts.budget > 0 {
		opts.deadline = time.Now().Add(opts.budget)
	}
	stopProfile, err := startProfiling(opts, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	rep, err := analyze(ctx, root, opts)
	stopProfile()
	if err != nil {
		return fail(stderr, err)
	}
	verdict, err := judge(root, opts, rep, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	if opts.deterministic {
		rep.ZeroTimings()
	}
	if err := emit(opts, rep, gateOf(verdict), stdout); err != nil {
		return fail(stderr, err)
	}
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "vxaudit: interrupted: partial report written")
		return 2
	}
	if !verdict.Fail {
		return 0
	}
	printReasons(opts, verdict, stderr)
	return 1
}

func budgetContext(ctx context.Context, opts options) (context.Context, context.CancelFunc) {
	if opts.budget <= 0 {
		return ctx, func() {}
	}
	return context.WithDeadline(ctx, opts.deadline.Add(mutate.BudgetGrace(opts.budget)))
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "vxaudit: %v\n", err)
	return 2
}

func analyze(ctx context.Context, root string, opts options) (*report.Report, error) {
	rep, err := analyzeModules(ctx, root, opts)
	if err != nil {
		return nil, err
	}
	rep.Summarize()
	rep.ApplyCost(opts.usdPerMinute, opts.runs)
	if err := exportTelemetry(ctx, rep); err != nil {
		fmt.Fprintln(os.Stderr, "vxaudit: telemetry:", err)
	}
	return rep, nil
}

func analyzeModule(ctx context.Context, root string, opts options) (*report.Report, error) {
	rep := &report.Report{
		Version:  report.Version,
		Tool:     "vxaudit",
		Root:     root,
		Patterns: opts.patterns,
		Findings: []report.Finding{},
	}
	pkgs, err := listPackages(ctx, rep, root, opts)
	if err != nil {
		return nil, err
	}
	if err := measure(rep, "smell", func() (int, error) {
		findings, err := smell.Check(root, pkgs)
		smell.Attach(root, findings)
		rep.Findings = append(rep.Findings, findings...)
		return len(findings), err
	}); err != nil {
		return nil, err
	}
	if opts.perf {
		if err := measure(rep, "perf", func() (int, error) {
			before := len(rep.Findings)
			err := perf.CheckInto(rep, root, pkgs)
			return len(rep.Findings) - before, err
		}); err != nil {
			return nil, err
		}
	}
	rep.Findings = excludeFindings(rep.Findings, effectiveExclude(root, opts))
	if opts.scale {
		if err := scalePass(ctx, rep, root, opts, pkgs); err != nil {
			return nil, err
		}
	}
	if opts.mutate {
		if err := mutatePass(ctx, rep, root, opts, excludeSources(root, pkgs, effectiveExclude(root, opts))); err != nil {
			return nil, err
		}
	}
	if opts.perfProve && ctx.Err() == nil {
		if err := measure(rep, "prove", func() (int, error) {
			err := perf.ProveInto(ctx, rep, root)
			return len(rep.Perf), err
		}); err != nil {
			return nil, err
		}
	}
	if opts.owners {
		if err := owners.Assign(root, rep); err != nil {
			return nil, err
		}
	}
	return rep, nil
}

func listPackages(ctx context.Context, rep *report.Report, root string, opts options) ([]golist.Package, error) {
	var pkgs []golist.Package
	err := measure(rep, "list", func() (int, error) {
		var err error
		pkgs, err = golist.LoadTags(ctx, root, opts.tags, opts.patterns)
		return len(pkgs), err
	})
	if err != nil || opts.shard == "" {
		return pkgs, err
	}
	index, total, err := shard.Parse(opts.shard)
	if err != nil {
		return nil, err
	}
	return shard.Select(pkgs, index, total), nil
}

func mutatePass(ctx context.Context, rep *report.Report, root string, opts options, pkgs []golist.Package) error {
	ctx, cancel := budgetContext(ctx, opts)
	defer cancel()
	return measure(rep, "mutate", func() (int, error) {
		m, err := mutate.Run(ctx, mutateOptions(root, opts), pkgs)
		rep.Mutation = m
		rep.Partial = m != nil && m.Partial()
		rep.Findings = append(rep.Findings, mutate.OrderDependentFindings(root, pkgs, m)...)
		return mutantCount(m), err
	})
}

func measure(rep *report.Report, name string, f func() (int, error)) error {
	pass, err := metrics.Measure(time.Now, name, f)
	rep.Passes = append(rep.Passes, pass)
	return err
}

func mutateOptions(root string, opts options) mutate.Options {
	return mutate.Options{
		Clock:            time.Now,
		Host:             hostenv.Env{Environ: os.Environ, Getenv: os.Getenv},
		Root:             root,
		Jobs:             opts.jobs,
		Matrix:           opts.matrix,
		Recheck:          opts.recheck,
		Verdict:          opts.verdict,
		Selection:        opts.selection,
		Scope:            opts.scope,
		TimeoutFactor:    opts.timeoutFactor,
		MinTimeout:       opts.minTimeout,
		MaxTimeout:       opts.maxTimeout,
		MemoryLimit:      memoryLimitBytes(opts.memoryLimit),
		Keep:             opts.keep,
		Since:            opts.since,
		CacheDir:         opts.cacheDir,
		Prune:            opts.prune,
		PinHistory:       opts.pinHistory,
		Oracle:           opts.oracle,
		Operators:        opts.operators,
		Arid:             opts.arid,
		Serial:           opts.serial,
		EachBuild:        opts.eachBuild,
		OneBuild:         opts.oneBuild,
		Tags:             opts.tags,
		TypeLoader:       opts.typeLoader,
		Builder:          opts.builder,
		Env:              opts.env,
		Setup:            opts.setup,
		UnsafeInPlace:    opts.unsafeInPlace,
		OverlapPrep:      opts.overlapPrep,
		Budget:           opts.budget,
		ListOnly:         opts.listMutants,
		EmitDir:          opts.emitDir,
		VerifyStandalone: opts.verifyStandalone,
		ConfirmSurvivors: opts.confirmSurvivors,
		Enumerate:        opts.enumerate,
		Only:             opts.only,
		Deadline:         opts.deadline,
		Log:              os.Stderr,
		Progress:         progressWriter(opts),
		ProgressEvery:    opts.progress,
		AutoBudget:       autoBudgetOf(opts),
		AutoBudgetOver:   autoBudgetOver,
	}
}

func progressWriter(opts options) io.Writer {
	if opts.quiet || opts.progress <= 0 {
		return nil
	}
	return os.Stderr
}

func autoBudgetOf(opts options) time.Duration {
	if opts.autoBudget {
		return defaultAutoBudget
	}
	return 0
}

func mutantCount(m *report.Mutation) int {
	if m == nil {
		return 0
	}
	return len(m.Mutants)
}

func scalePass(ctx context.Context, rep *report.Report, root string, opts options, pkgs []golist.Package) error {
	return measure(rep, "scale", func() (int, error) {
		found, stats, err := scale.Check(ctx, root, pkgs, scale.Options{Seed: opts.scaleSeed, Only: opts.scaleOnly, List: opts.scaleList, Tags: opts.tags, Log: os.Stderr})
		rep.Findings = append(rep.Findings, found...)
		fmt.Fprintf(os.Stderr, "vxaudit: scale: candidates=%d probed=%d seeded=%d panics=%d proven=%d build_failed=%d\n", stats.Candidates, stats.Probed, stats.Seeded, stats.Panics, stats.Proven, stats.BuildFailed)
		return len(found), err
	})
}

func memoryLimitBytes(v string) int64 {
	v = strings.ToUpper(strings.TrimSpace(v))
	if v == "" {
		return 0
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(v, "K"):
		mult, v = 1<<10, strings.TrimSuffix(v, "K")
	case strings.HasSuffix(v, "M"):
		mult, v = 1<<20, strings.TrimSuffix(v, "M")
	case strings.HasSuffix(v, "G"):
		mult, v = 1<<30, strings.TrimSuffix(v, "G")
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n * mult
}
