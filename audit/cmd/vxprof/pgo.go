package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

const pgoWeight = 4

func runPGO(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var root, tags, run, mainDir, out string
	var jobs, weight int
	var timeout time.Duration
	var write, verify bool
	fl := flag.NewFlagSet("pgo", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&root, "C", ".", "module directory to run in")
	fl.StringVar(&tags, "tags", "", "build tags")
	fl.StringVar(&run, "run", "", "regexp of test names whose CPU profile counts -weight times in the PGO profile")
	fl.IntVar(&weight, "weight", pgoWeight, "how many times a test matching -run counts")
	fl.IntVar(&jobs, "j", 0, "parallel processes (default all CPUs)")
	fl.StringVar(&mainDir, "main", ".", "main package directory, relative to -C; its default.pgo is the target")
	fl.DurationVar(&timeout, "timeout", 10*time.Minute, "timeout of one test process")
	fl.BoolVar(&write, "write", false, "write default.pgo in the main package instead of printing the diff, only when a paired benchmark run shows no regression and at least one significant gain")
	fl.StringVar(&out, "o", "", "also write the merged profile to this file, with no benchmark gate (like go tool pprof -proto)")
	fl.BoolVar(&verify, "verify", false, "build the main package with -pgo=off and with the profile, and report the binary size delta")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var re *regexp.Regexp
	if run != "" {
		var err error
		if re, err = regexp.Compile(run); err != nil {
			return fail(stderr, fmt.Errorf("-run: %w", err))
		}
	}
	res, err := prof.ProfileTests(ctx, prof.Options{Root: root, Patterns: fl.Args(), Tags: tags, Jobs: jobs, Timeout: timeout, NoAlloc: true})
	if err != nil {
		return fail(stderr, err)
	}
	p, err := res.PGOProfile(re, weight)
	if err != nil {
		return fail(stderr, err)
	}
	var buf bytes.Buffer
	if err := p.Encode(&buf); err != nil {
		return fail(stderr, err)
	}
	if out != "" {
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "wrote %s: %d bytes\n", out, buf.Len())
	}
	dir := filepath.Join(root, mainDir)
	if err := prof.CheckMain(ctx, dir); err != nil {
		return fail(stderr, err)
	}
	target := filepath.Join(dir, "default.pgo")
	candidate := target
	if !write {
		tmp, err := os.MkdirTemp("", "vxprof-pgo-")
		if err != nil {
			return fail(stderr, err)
		}
		defer os.RemoveAll(tmp)
		candidate = filepath.Join(tmp, "default.pgo")
	}
	if write {
		tmp, err := os.MkdirTemp("", "vxprof-pgo-")
		if err != nil {
			return fail(stderr, err)
		}
		defer os.RemoveAll(tmp)
		trial := filepath.Join(tmp, "default.pgo")
		if err := os.WriteFile(trial, buf.Bytes(), 0o644); err != nil {
			return fail(stderr, err)
		}
		if code := verifyPGO(ctx, root, tags, fl.Args(), trial, timeout, stdout, stderr); code != 0 {
			return code
		}
	}
	if err := os.WriteFile(candidate, buf.Bytes(), 0o644); err != nil {
		return fail(stderr, err)
	}
	if write {
		fmt.Fprintf(stdout, "wrote %s: %d bytes\n", target, buf.Len())
	} else if err := writePGODiff(stdout, target, buf.Len(), p); err != nil {
		return fail(stderr, err)
	}
	if verify {
		d, err := prof.Verify(ctx, dir, candidate)
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "binary: %d bytes without -pgo, %d with (%+d, %+.2f%%)\n", d.Without, d.With, d.With-d.Without, 100*float64(d.With-d.Without)/float64(d.Without))
	}
	return 0
}

const pgoSlowerAlpha = 0.05

var runPairedBenchmarks = prof.RunPairedBenchmarks

func verifyPGO(ctx context.Context, root, tags string, patterns []string, trial string, timeout time.Duration, stdout, stderr io.Writer) int {
	bo := prof.BenchOptions{Root: root, Patterns: patterns, Tags: tags, Bench: ".", Count: 10, BenchTime: "100ms", Timeout: timeout, KeepGoing: true, Against: "HEAD", BasePgo: "off", HeadPgo: trial}
	bo.Processes = pairedProcesses(bo.Count, 0)
	pairs, _, err := runPairedBenchmarks(ctx, bo)
	if err != nil {
		return fail(stderr, fmt.Errorf("verifying the profile: %w", err))
	}
	verdicts := prof.CheckBenchPaired(pairs, benchTolNs, benchTolAlloc)
	faster := 0
	for _, v := range verdicts {
		if v.Metric == "bench_ns_op" && v.Improvement {
			faster++
		}
	}
	fmt.Fprintf(stdout, "paired benchmarks, PGO off against the new profile: %d benchmarks, %d significantly faster\n", len(pairs), faster)
	for _, v := range verdicts {
		if v.Regression || v.Improvement {
			word := "faster"
			if v.Regression {
				word = "slower"
			}
			fmt.Fprintf(stdout, "  %-10s %-16s %s  %+.1f%% [%+.1f, %+.1f]\n", word, v.Metric, v.Test, v.DeltaPct, v.CILoPct, v.CIHiPct)
		}
	}
	geomean, pSlower, n := prof.AggregateShift(verdicts)
	fmt.Fprintf(stdout, "overall: geometric mean %+.2f%% over %d benchmarks, p(slower)=%.3f\n", geomean, n, pSlower)
	switch {
	case geomean > 0 && pSlower < pgoSlowerAlpha:
		fmt.Fprintln(stderr, "vxprof pgo: refusing to write default.pgo: the benchmarks are significantly slower overall with it")
		return 1
	case faster == 0:
		fmt.Fprintln(stderr, "vxprof pgo: refusing to write default.pgo: no benchmark is significantly faster with it")
		return 1
	}
	return 0
}

func writePGODiff(w io.Writer, target string, size int, p *prof.Profile) error {
	old := &prof.Profile{}
	oldSize := 0
	data, err := os.ReadFile(target)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	default:
		if old, err = prof.Decode(data); err != nil {
			return err
		}
		oldSize = len(data)
	}
	fmt.Fprintf(w, "size: %d -> %d bytes (%+d) for %s\n", oldSize, size, size-oldSize, target)
	fmt.Fprintln(w, "top 10 functions by flat CPU (old -> new):")
	for _, d := range prof.TopDiffs(old, p, 10) {
		fmt.Fprintf(w, "  %6.2f%% -> %6.2f%%  %s\n", d.OldPct, d.NewPct, d.Name)
	}
	return nil
}
