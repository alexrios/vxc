// Command vxprof profiles Go tests one by one: per-test pprof profiles, exact call probes, causal virtual speedups and a regression budget.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/prof"
	"github.com/versatile-sh/vxc/audit/report"
)

const usage = `usage: vxprof <command> [flags] [packages]

commands:
  tests    one profile per test (one process per package, split by pprof labels; -isolate for one process per test): top functions, who pays for a function, pprof output, budget gate
  probe    exact call counts and time per function, with the probe overhead
  bench    run benchmarks -count times and gate them against the budget with Mann-Whitney and a median delta interval
  leaks    per test: goroutines left alive and heap retained after it returns
  pgo      merge per-test CPU profiles into a default.pgo that go build -pgo accepts
  trace    a native execution trace of the tests with a window and the collections of each test
  causal   ranking only: which hot function would pay most if it were faster (the gains are not a magnitude to promise)

run "vxprof <command> -h" for the flags`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	prof.Clock = time.Now
	prof.Environ = os.Environ
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	var cmd func(context.Context, []string, io.Writer, io.Writer) int
	switch args[0] {
	case "tests":
		cmd = runTests
	case "probe":
		cmd = runProbe
	case "causal":
		cmd = runCausal
	case "bench":
		cmd = runBench
	case "leaks":
		cmd = runLeaks
	case "pgo":
		cmd = runPGO
	case "trace":
		cmd = runTrace
	case "-h", "-help", "--help":
		fmt.Fprintln(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "vxprof: unknown command %q\n%s\n", args[0], usage)
		return 2
	}
	return cmd(ctx, args[1:], stdout, stderr)
}

type common struct {
	opts   prof.Options
	format string
	out    string
	detail string
	quiet  bool
}

func (c *common) bind(fl *flag.FlagSet) {
	fl.StringVar(&c.opts.Root, "C", ".", "module directory to run in")
	fl.StringVar(&c.opts.Run, "run", "", "regexp of test names to include")
	fl.StringVar(&c.opts.Tags, "tags", "", "build tags")
	fl.IntVar(&c.opts.Repeat, "repeat", 1, "run each test N times inside one process, to collect more CPU samples")
	fl.IntVar(&c.opts.Runs, "runs", 1, "measured runs per side")
	fl.IntVar(&c.opts.Jobs, "j", 0, "parallel processes (default all CPUs, half with -isolate)")
	fl.BoolVar(&c.opts.NoAlloc, "no-alloc", false, "skip the allocation profile run of every test, about half of the cost")
	fl.BoolVar(&c.opts.AllocNativeAll, "alloc-native-all", false, "with -alloc-stable, run four plain executions for every test whose allocation varies, not only those with no proven cause; slow on large packages")
	fl.IntVar(&c.opts.AllocNativeReps, "alloc-native-reps", 0, "also run N plain executions of every test under the exact run's environment and report each as alloc_native_series: the reference an exact value is compared with")
	fl.BoolVar(&c.opts.AllocStable, "alloc-stable", false, "with exact allocation, also report alloc_stable: the allocation of each test after a warm-up run and two GCs: the most frequent of up to ten samples from two processes of the same build, cut short per process by a time budget")
	fl.DurationVar(&c.opts.AllocTestBudget, "alloc-test-budget", 0, "longest one test may run under the rate-1 heap profile before the rate is lowered and the test reported as not measured (default 1m, negative disables)")
	fl.BoolVar(&c.opts.AllocFast, "alloc-fast", false, "count allocations per process instead of by test frame: cheaper, approximate, includes goroutines the test spawned")
	fl.IntVar(&c.opts.TopN, "top", 10, "top functions kept per test")
	fl.DurationVar(&c.opts.Timeout, "timeout", 0, "timeout of one test process (default 10m, 60m under exact allocation, whose rate-1 heap profile is far slower)")
	fl.StringVar(&c.format, "format", "pretty", "pretty, json or ai")
	fl.StringVar(&c.detail, "detail", "normal", "verbosity of pretty and ai: summary (totals only), normal, or full (every kept function); json ignores it")
	fl.BoolVar(&c.quiet, "q", false, "print one line of totals instead of the report")
	fl.StringVar(&c.out, "o", "", "write the output here instead of stdout")
}

func (c *common) parse(name string, fl *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	fl.SetOutput(stderr)
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if c.format != "pretty" && c.format != "json" && c.format != "ai" {
		fmt.Fprintf(stderr, "vxprof %s: unknown -format %q (pretty, json, ai)\n", name, c.format)
		return 2, false
	}
	detail, err := report.ParseDetail(c.detail)
	if err != nil {
		fmt.Fprintf(stderr, "vxprof %s: %v\n", name, err)
		return 2, false
	}
	c.detail = detail
	c.opts.Patterns = fl.Args()
	return 0, true
}

func (c *common) write(o *prof.Output, stdout io.Writer) error {
	w := stdout
	if c.out != "" {
		f, err := os.Create(c.out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	if c.quiet {
		return prof.WriteQuiet(w, o)
	}
	switch c.format {
	case "json":
		return prof.WriteJSON(w, o)
	case "ai":
		return prof.WriteAI(w, o.Apply(report.RenderOptions{Detail: c.detail}))
	}
	return prof.WritePretty(w, o.Apply(report.RenderOptions{Detail: c.detail}))
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "vxprof:", err)
	return 2
}

func runProbe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var c common
	var only string
	var exact, noRefine bool
	fl := flag.NewFlagSet("probe", flag.ContinueOnError)
	c.bind(fl)
	fl.StringVar(&only, "only", "", "regexp of qualified function names to probe (default all)")
	fl.BoolVar(&exact, "exact", false, "time every call of every function instead of sampling")
	fl.BoolVar(&noRefine, "no-refine", false, "keep probing functions that cost under 200 ns per call even when the probes more than double the run")
	if code, ok := c.parse("probe", fl, args, stderr); !ok {
		return code
	}
	res, err := prof.Probe(ctx, prof.ProbeOptions{Options: c.opts, Only: only, Exact: exact, NoRefine: noRefine})
	if err != nil {
		return fail(stderr, err)
	}
	o := prof.NewOutput()
	o.Probes = res
	if err := c.write(o, stdout); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func runCausal(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var c common
	var only string
	var exact bool
	var targets int
	var speedup float64
	var cpuTime bool
	var profiles int
	var expect []prof.Expectation
	fl := flag.NewFlagSet("causal", flag.ContinueOnError)
	c.bind(fl)
	fl.StringVar(&only, "only", "", "regexp of qualified function names to probe (default all)")
	fl.BoolVar(&exact, "exact", false, "time every call of every function instead of sampling")
	fl.IntVar(&targets, "targets", 3, "how many of the busiest functions to test")
	fl.Float64Var(&speedup, "speedup", 0.5, "fraction of its time each target is virtually made faster")
	fl.BoolVar(&cpuTime, "cpu-time", false, "measure process CPU time instead of wall and delay on the thread CPU clock: immune to machine load, for CPU-bound code")
	fl.IntVar(&profiles, "profiles", 5, "plain profile runs whose median share and spread feed the prediction; an effect whose spread exceeds it is not ranked")
	fl.Func("expect", "EXPERIMENTAL, REGEXP=SPEEDUP[:REMOVED]: in 4 bench runs over 11 real patches it predicted within 1.5x of the real gain for 6 to 9 of them, noise coming from the measured speedup you supply. The measured cumulative CPU speedup of a patched call tree and the fraction of all allocated bytes it no longer allocates; repeatable", func(v string) error {
		x, err := prof.ParseExpectation(v)
		expect = append(expect, x)
		return err
	})
	if code, ok := c.parse("causal", fl, args, stderr); !ok {
		return code
	}
	res, err := prof.Causal(ctx, prof.CausalOptions{ProbeOptions: prof.ProbeOptions{Options: c.opts, Only: only, Exact: exact}, Targets: targets, Speedup: speedup, CPUTime: cpuTime, Profiles: profiles, Expect: expect})
	if err != nil {
		return fail(stderr, err)
	}
	o := prof.NewOutput()
	o.Causal = res
	if err := c.write(o, stdout); err != nil {
		return fail(stderr, err)
	}
	return 0
}
