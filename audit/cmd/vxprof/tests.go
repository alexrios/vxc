package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

const budgetRuns = 5

type budgetFlags struct {
	path    string
	ratchet bool
	update  bool
	tol     prof.Tolerance
}

func runTests(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var c common
	var who, pprofPath string
	var b budgetFlags
	var isolate, alloc bool
	fl := flag.NewFlagSet("tests", flag.ContinueOnError)
	c.bind(fl)
	fl.StringVar(&who, "who", "", "list the tests that pay for functions whose name contains this")
	fl.StringVar(&pprofPath, "pprof", "", "write one pprof profile of every test (cpu and alloc, labelled by test)")
	fl.StringVar(&b.path, "budget", "", "budget file: fail on a significant regression against it")
	fl.BoolVar(&b.ratchet, "ratchet", false, "with -budget, tighten the file with significant improvements and new tests")
	fl.BoolVar(&b.update, "update", false, "with -budget, overwrite the file with this run")
	fl.Float64Var(&b.tol.Wall, "tol-wall", prof.DefaultTolerance.Wall, "relative wall growth tolerated")
	fl.Float64Var(&b.tol.Alloc, "tol-alloc", prof.DefaultTolerance.Alloc, "relative allocation growth tolerated")
	fl.Float64Var(&b.tol.WallFloorMS, "floor-wall-ms", prof.DefaultTolerance.WallFloorMS, "absolute wall growth in ms a regression must also exceed")
	fl.Float64Var(&b.tol.AllocFloorBytes, "floor-alloc-bytes", prof.DefaultTolerance.AllocFloorBytes, "absolute allocation growth in bytes a regression must also exceed")
	fl.BoolVar(&c.opts.Block, "block", false, "attribute goroutine blocking time (block profile) to tests; labeled mode only, nothing under -isolate; no allocation run unless -budget")
	fl.BoolVar(&c.opts.Mutex, "mutex", false, "attribute mutex contention time (mutex profile) to tests; labeled mode only, nothing under -isolate; no allocation run unless -budget")
	fl.BoolVar(&alloc, "alloc", false, "attribute allocations to tests by test frame under a rate-1 heap profile; cpu columns are then omitted and wall is not comparable")
	fl.BoolVar(&isolate, "isolate", false, "run every test in its own process (exact per-test wall and tests that leak goroutines); default is one process per package with pprof labels")
	if code, ok := c.parse("tests", fl, args, stderr); !ok {
		return code
	}
	c.opts.Isolate = isolate
	if b.path != "" && c.opts.NoAlloc {
		return fail(stderr, errors.New("-budget gates allocations: drop -no-alloc"))
	}
	if !alloc && !c.opts.AllocFast && b.path == "" {
		c.opts.NoAlloc = true
	}
	if b.path != "" && c.opts.Runs < budgetRuns {
		c.opts.Runs = budgetRuns
	}
	res, err := prof.ProfileTests(ctx, c.opts)
	if err != nil {
		return fail(stderr, err)
	}
	o := prof.NewOutput()
	o.Mode, o.Tests, o.Shared, o.Note, o.Timings = res.Mode(), res.Tests, res.Shared, res.Note, res.Timings
	if pprofPath != "" {
		if err := writePprof(pprofPath, res); err != nil {
			return fail(stderr, err)
		}
	}
	code, err := gate(&b, res, o)
	if err != nil {
		return fail(stderr, err)
	}
	if err := c.write(o, stdout); err != nil {
		return fail(stderr, err)
	}
	if who != "" {
		writeWho(stdout, res.WhoPays(who))
	}
	return code
}

func writePprof(path string, res *prof.Result) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return res.Merged().Encode(f)
}

func gate(b *budgetFlags, res *prof.Result, o *prof.Output) (int, error) {
	if b.path == "" {
		return 0, nil
	}
	base, err := prof.LoadBaseline(b.path)
	switch {
	case errors.Is(err, os.ErrNotExist) && (b.update || b.ratchet):
		return 0, prof.KeepBenchmarks(prof.NewBaseline(res), base).Save(b.path)
	case err != nil:
		return 0, err
	case b.update:
		return 0, prof.KeepBenchmarks(prof.NewBaseline(res), base).Save(b.path)
	}
	o.Verdicts = prof.Check(base, res, b.tol)
	o.Gate = &b.tol
	if prof.Regressed(o.Verdicts) {
		return 1, nil
	}
	if b.ratchet {
		return 0, prof.Ratchet(base, res, o.Verdicts).Save(b.path)
	}
	return 0, nil
}

func writeWho(w io.Writer, payers []prof.Payer) {
	for _, p := range payers {
		fmt.Fprintf(w, "pays %-40s cum cpu %8.1fms (%4.1f%%) alloc %d  %s\n", p.Test, float64(p.CumCPU)/1e6, p.SharePct, p.CumAlloc, p.Function)
	}
}
