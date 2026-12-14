package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

const (
	benchMinSamples = 5
	benchMinPairs   = 20
	benchTolNs      = 0.05
	benchTolAlloc   = 0.05
)

func runBench(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var c common
	var bo prof.BenchOptions
	var budget string
	var ratchet, update bool
	var tolNs, tolAlloc float64
	var pgo, basePgo, headPgo string
	fl := flag.NewFlagSet("bench", flag.ContinueOnError)
	fl.StringVar(&c.opts.Root, "C", ".", "module directory to run in")
	fl.StringVar(&bo.Bench, "bench", ".", "regexp of benchmark names to run")
	fl.IntVar(&bo.Count, "count", 10, "runs of each benchmark per process (the budget gate needs at least 5 samples, count times processes)")
	fl.StringVar(&bo.BenchTime, "benchtime", "", "go test -benchtime of every run (default the go test default)")
	fl.StringVar(&bo.Tags, "tags", "", "build tags")
	fl.DurationVar(&bo.Timeout, "timeout", 10*time.Minute, "timeout of the benchmarks of one package")
	fl.IntVar(&bo.Processes, "processes", 1, "launches of each test binary, -count runs each: more than one puts the process-to-process variance into the samples")
	fl.BoolVar(&bo.KeepGoing, "keep-going", false, "keep the benchmarks of a package whose run failed instead of stopping")
	fl.StringVar(&c.format, "format", "pretty", "pretty, json or ai")
	fl.StringVar(&c.out, "o", "", "write the output here instead of stdout")
	fl.StringVar(&budget, "budget", "", "budget file: fail on a significant regression against it")
	fl.BoolVar(&ratchet, "ratchet", false, "with -budget, tighten the file with significant improvements and new benchmarks")
	fl.BoolVar(&update, "update", false, "with -budget, record this run in the file")
	fl.Float64Var(&tolNs, "tol-ns", benchTolNs, "relative time per op growth tolerated")
	fl.Float64Var(&tolAlloc, "tol-alloc", benchTolAlloc, "relative bytes and allocations per op growth tolerated")
	fl.StringVar(&bo.Against, "against", "", "git revision of the base: run it and the working tree interleaved, base then head, and gate the pairs")
	fl.StringVar(&pgo, "pgo", "", "PGO of the test binaries: a profile file, auto (go default) or off; single run only")
	fl.StringVar(&basePgo, "base-pgo", "", "with -against, PGO of the base side: a profile file, auto or off")
	fl.StringVar(&headPgo, "head-pgo", "", "with -against, PGO of the working-tree side: a profile file, auto or off; with the same source, -base-pgo off -head-pgo <file> measures PGO alone")
	if code, ok := c.parse("bench", fl, args, stderr); !ok {
		return code
	}
	bo.Root, bo.Patterns = c.opts.Root, c.opts.Patterns
	bo.BuildDir = benchBuildDir(bo.Root)
	if bo.Against == "" && (basePgo != "" || headPgo != "") {
		return fail(stderr, errors.New("-base-pgo and -head-pgo need -against; use -pgo for a single run"))
	}
	if bo.Against != "" && pgo != "" {
		return fail(stderr, errors.New("-pgo is for a single run; with -against use -base-pgo and -head-pgo"))
	}
	var err error
	if bo.Pgo, err = resolvePGO(pgo); err != nil {
		return fail(stderr, err)
	}
	if bo.BasePgo, err = resolvePGO(basePgo); err != nil {
		return fail(stderr, err)
	}
	if bo.HeadPgo, err = resolvePGO(headPgo); err != nil {
		return fail(stderr, err)
	}
	if bo.Against != "" {
		if budget != "" {
			return fail(stderr, errors.New("-against and -budget are separate gates"))
		}
		if !flagSet(fl, "processes") {
			bo.Processes = pairedProcesses(bo.Count, bo.Processes)
		}
		return runPairedBench(ctx, bo, c, tolNs, tolAlloc, stdout, stderr)
	}
	if budget != "" && bo.Count*max(bo.Processes, 1) < benchMinSamples {
		return fail(stderr, errors.New("the gate needs at least 5 samples"))
	}
	rs, err := prof.RunBenchmarks(ctx, bo)
	if err != nil {
		return fail(stderr, err)
	}
	o := prof.NewOutput()
	o.Mode, o.Benchmarks = "bench", rs
	code, err := benchGate(budget, ratchet, update, tolNs, tolAlloc, rs, o)
	if err != nil {
		return fail(stderr, err)
	}
	if err := c.write(o, stdout); err != nil {
		return fail(stderr, err)
	}
	return code
}

func resolvePGO(v string) (string, error) {
	switch v {
	case "", "auto", "off":
		return v, nil
	}
	abs, err := filepath.Abs(v)
	if err != nil {
		return "", fmt.Errorf("-pgo %s: %w", v, err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("-pgo %s: %w", v, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("-pgo %s: is a directory, want a profile file", v)
	}
	return abs, nil
}

var benchCacheRoot = func() (string, error) { return os.UserCacheDir() }

func runPairedBench(ctx context.Context, bo prof.BenchOptions, c common, tolNs, tolAlloc float64, stdout, stderr io.Writer) int {
	pairs, head, err := prof.RunPairedBenchmarks(ctx, bo)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stderr, "pairs: %d per benchmark (count %d x processes %d), %d benchmarks\n", minPairs(pairs), bo.Count, max(bo.Processes, 1), len(pairs))
	o := prof.NewOutput()
	o.Mode, o.Benchmarks = "bench", head
	o.Verdicts = prof.CheckBenchPaired(pairs, tolNs, tolAlloc)
	if err := c.write(o, stdout); err != nil {
		return fail(stderr, err)
	}
	if prof.Regressed(o.Verdicts) {
		return 1
	}
	return 0
}

func pairedProcesses(count, processes int) int {
	perProcess := max(count, 1)
	if perProcess*max(processes, 1) >= benchMinPairs {
		return processes
	}
	return (benchMinPairs + perProcess - 1) / perProcess
}

func minPairs(pairs []prof.BenchPair) int {
	n := 0
	for i, p := range pairs {
		if i == 0 || len(p.BaseNs) < n {
			n = len(p.BaseNs)
		}
	}
	return n
}

func flagSet(fl *flag.FlagSet, name string) bool {
	set := false
	fl.Visit(func(f *flag.Flag) {
		set = set || f.Name == name
	})
	return set
}

func benchBuildDir(root string) string {
	base, err := benchCacheRoot()
	if err != nil {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(base, "vxprof", "bench", hex.EncodeToString(sum[:8]))
}

func benchGate(path string, ratchet, update bool, tolNs, tolAlloc float64, rs []prof.BenchResult, o *prof.Output) (int, error) {
	if path == "" {
		return 0, nil
	}
	base, err := prof.LoadBaseline(path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return 0, err
	}
	if missing || update {
		return 0, prof.NewBenchBaseline(base, rs).Save(path)
	}
	o.Verdicts = prof.CheckBenchTol(base, rs, tolNs, tolAlloc)
	if prof.Regressed(o.Verdicts) {
		return 1, nil
	}
	if ratchet {
		return 0, prof.RatchetBench(base, rs, o.Verdicts).Save(path)
	}
	return 0, nil
}
