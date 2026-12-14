package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/apply"
	"github.com/versatile-sh/vxc/audit/internal/gen"
	"github.com/versatile-sh/vxc/audit/report"
)

func runGen(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("gen", flag.ContinueOnError)
	fl.SetOutput(stderr)
	reportPath := fl.String("report", "", "JSON report of a mutation run")
	root := fl.String("root", "", "module root; default is the report root")
	tags := fl.String("tags", "", "comma-separated build tags")
	out := fl.String("o", "", "write the updated report here; default rewrites -report unless -dry-run")
	dryRun := fl.Bool("dry-run", false, "prove the tests and print them, write nothing")
	diff := fl.Bool("diff", false, "print a unified diff of every test file")
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	if *reportPath == "" {
		fmt.Fprintln(stderr, "vxaudit gen: -report is required")
		return 2
	}
	rep, err := report.Load(*reportPath)
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit gen: %v\n", err)
		return 2
	}
	res, err := gen.Run(context.Background(), rep, gen.Options{Root: *root, DryRun: *dryRun, Tags: *tags})
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit gen: %v\n", err)
		return 2
	}
	printGen(stdout, res, *diff)
	if *dryRun {
		return 0
	}
	dest := *out
	if dest == "" {
		dest = *reportPath
	}
	if err := writeReportFile(dest, rep); err != nil {
		fmt.Fprintf(stderr, "vxaudit gen: %v\n", err)
		return 2
	}
	return 0
}

func printGen(w io.Writer, r *gen.Result, diff bool) {
	fmt.Fprintf(w, "survived %d -> %d; score %.1f%% -> %.1f%%; killed by generated tests: %d\n",
		r.SurvivedBefore, r.SurvivedAfter, r.ScoreBefore*100, r.ScoreAfter*100, r.Killed)
	fmt.Fprintf(w, "not eligible: %d; no distinguishing input: %d; refused: %d\n", r.NotEligible, r.NoInput, len(r.Refused))
	for _, c := range r.Changes {
		fmt.Fprintf(w, "test file: %s\n", c.Rel)
		if diff {
			io.WriteString(w, apply.Unified(c.Rel, string(c.Old), string(c.New)))
		}
	}
	for _, f := range r.Refused {
		fmt.Fprintf(w, "refused mutant %d (%s): %s\n", f.Mutant, f.Function, f.Reason)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(w, "note: %s\n", n)
	}
}

func writeReportFile(path string, rep *report.Report) error {
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
