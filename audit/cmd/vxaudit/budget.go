package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/versatile-sh/vxc/audit/internal/insights"
	"github.com/versatile-sh/vxc/audit/report"
)

const millisPerMinute = 60_000

var budgetFormats = map[string]bool{"list": true, "go-test": true, "json": true, "ai": true}

func runBudget(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("budget", flag.ContinueOnError)
	fl.SetOutput(stderr)
	reportPath := fl.String("report", "", "report.json of a run with -mutate, for the kill matrix")
	minutes := fl.Float64("minutes", 0, "wall-clock budget in minutes")
	percent := fl.Float64("percent", 0, "budget as a percent of the suite wall time")
	format := fl.String("format", "list", "list, go-test, json or ai")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *reportPath == "" {
		fmt.Fprintln(stderr, "vxaudit budget: -report is required")
		return 2
	}
	if (*minutes > 0) == (*percent > 0) {
		fmt.Fprintln(stderr, "vxaudit budget: give exactly one of -minutes or -percent")
		return 2
	}
	if !budgetFormats[*format] {
		fmt.Fprintf(stderr, "vxaudit budget: unknown -format %q (list, go-test, json, ai)\n", *format)
		return 2
	}
	rep, err := report.Load(*reportPath)
	if err != nil {
		return fail(stderr, err)
	}
	if rep.Mutation == nil {
		return fail(stderr, errors.New("report has no mutation pass: run analyze with -mutate"))
	}
	budgetMS := int64(*minutes * millisPerMinute)
	if *percent > 0 {
		budgetMS = int64(*percent / 100 * float64(insights.SuiteWallMS(rep.Mutation.Tests)))
	}
	plan := insights.PlanBudget(rep.Mutation.Mutants, rep.Mutation.Tests, budgetMS)
	if err := insights.WriteBudget(stdout, *format, plan); err != nil {
		return fail(stderr, err)
	}
	return 0
}
