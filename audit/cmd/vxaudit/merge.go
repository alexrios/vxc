package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/merge"
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/internal/runhistory"
	"github.com/versatile-sh/vxc/audit/report"
)

type mergeOptions struct {
	out          string
	format       string
	usdPerMinute float64
	runs         int
	inputs       []string
	gate         options
	gating       bool
	emit         emitFlag
	history      string
}

func parseMergeFlags(args []string, stderr io.Writer) (mergeOptions, error) {
	var o mergeOptions
	fs := flag.NewFlagSet("vxaudit merge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.out, "o", "-", "output file, - for stdout")
	fs.StringVar(&o.format, "format", "", "pretty, md, ai, json, sarif or agent (default: pretty on stdout, json in a file)")
	fs.Float64Var(&o.usdPerMinute, "usd-per-minute", 0.008, "CI price in USD per minute")
	fs.IntVar(&o.runs, "runs-per-month", 1000, "CI runs of this suite per month")
	o.gate.maxSurvived = -1
	fs.Float64Var(&o.gate.failUnder, "fail-under", 0, "exit 1 when the mutation score is below this value, 0 to 1")
	fs.IntVar(&o.gate.maxSurvived, "max-survived", -1, "exit 1 when more mutants than this survive, -1 to disable")
	fs.StringVar(&o.gate.policyPath, "policy", "", "alias of -config")
	fs.StringVar(&o.gate.policyPath, "config", "", "config file, YAML or JSON (default: .vxaudit.yaml, .vxaudit.yml or .vxaudit.json in the working directory)")
	fs.StringVar(&o.gate.baseline, "baseline", "", "baseline file of accepted debt; a missing file means no baseline")
	fs.BoolVar(&o.gate.allowPartial, "allow-partial", false, "exit 0 even when a package's tests could not be built or run, or a mutant has no verdict")
	fs.StringVar(&o.history, "history", "", "run history file to update with the time of every test of the merged run, so the next -shard-history splits by it")
	fs.Var(&o.emit, "emit", "also write the report as FORMAT=FILE, repeatable")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.inputs = fs.Args()
	if len(o.inputs) == 0 {
		return o, errors.New("merge: want at least one report file")
	}
	if o.usdPerMinute < 0 || o.runs < 0 {
		return o, errors.New("-usd-per-minute and -runs-per-month: want 0 or more")
	}
	if o.gate.failUnder < 0 || o.gate.failUnder > 1 || o.gate.maxSurvived < -1 {
		return o, errors.New("-fail-under wants 0 to 1 and -max-survived wants -1 or more")
	}
	o.gating = o.gate.failUnder > 0 || o.gate.maxSurvived >= 0 || o.gate.policyPath != "" || o.gate.baseline != ""
	var err error
	o.format, err = resolveFormat(o.format, o.out)
	return o, err
}

func runMerge(args []string, stdout, stderr io.Writer) int {
	o, err := parseMergeFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return fail(stderr, err)
	}
	rep, sharded, err := mergeReports(o)
	if err != nil {
		return fail(stderr, err)
	}
	if err := recordHistory(o.history, rep); err != nil {
		return fail(stderr, err)
	}
	opts := o.gate
	opts.out, opts.format = o.out, o.format
	var gate *report.Gate
	var verdict policy.Verdict
	if sharded || o.gating {
		dir, err := os.Getwd()
		if err != nil {
			return fail(stderr, fmt.Errorf("working directory: %w", err))
		}
		if verdict, err = judge(dir, opts, rep, stderr); err != nil {
			return fail(stderr, err)
		}
		if failed := failedTests(rep); sharded && failed > 0 {
			verdict.Fail = true
			verdict.Reasons = append(verdict.Reasons, fmt.Sprintf("%d tests failed", failed))
		}
		gate = gateOf(verdict)
	}
	if err := emit(opts, rep, gate, stdout); err != nil {
		return fail(stderr, err)
	}
	if err := emitExtra(o.emit, opts, rep, gate); err != nil {
		return fail(stderr, err)
	}
	if gate != nil && verdict.Fail {
		printReasons(opts, verdict, stderr)
		return 1
	}
	return 0
}

func recordHistory(path string, rep *report.Report) error {
	if path == "" || rep.Run == nil {
		return nil
	}
	store, err := runhistory.Load(path)
	if err != nil {
		return err
	}
	for _, p := range rep.Run.Packages {
		for _, t := range p.Tests {
			switch t.Status {
			case "pass", "flaky":
				store.Add(p.Path, t.Name, "", 1, 0, int64(t.Seconds*1000))
			case "fail":
				store.Add(p.Path, t.Name, "", 0, 1, int64(t.Seconds*1000))
			}
		}
	}
	return runhistory.Save(path, store)
}

func failedTests(rep *report.Report) int {
	if rep.Run == nil {
		return 0
	}
	n := 0
	for _, p := range rep.Run.Packages {
		for _, t := range p.Tests {
			if t.Status == "fail" {
				n++
			}
		}
	}
	return n
}

func mergeFiles(o mergeOptions) (*report.Report, error) {
	rep, _, err := mergeReports(o)
	return rep, err
}

func mergeReports(o mergeOptions) (*report.Report, bool, error) {
	reports := make([]*report.Report, 0, len(o.inputs))
	for _, path := range o.inputs {
		r, err := report.Load(path)
		if err != nil {
			return nil, false, err
		}
		reports = append(reports, r)
	}
	sharded := reports[0].Shard != nil
	rep, err := merge.Merge(reports...)
	if err != nil {
		return nil, false, err
	}
	if rep.Findings == nil {
		rep.Findings = []report.Finding{}
	}
	if rep.Passes == nil {
		rep.Passes = []report.Pass{}
	}
	rep.Summarize()
	rep.ApplyCost(o.usdPerMinute, o.runs)
	return rep, sharded, nil
}
