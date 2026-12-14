package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/apply"
	"github.com/versatile-sh/vxc/audit/report"
)

func runApply(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("apply", flag.ContinueOnError)
	fl.SetOutput(stderr)
	reportPath := fl.String("report", "", "JSON report of a run whose mutation prune is proven")
	dryRun := fl.Bool("dry-run", false, "print what would change and write nothing")
	diff := fl.Bool("diff", false, "print a unified diff of every change")
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	if *reportPath == "" {
		fmt.Fprintln(stderr, "vxaudit apply: -report is required")
		return 2
	}
	rep, err := report.Load(*reportPath)
	if err != nil {
		return applyFail(stderr, err)
	}
	plan, err := apply.Build(rep)
	if err != nil {
		return applyFail(stderr, err)
	}
	printPlan(stdout, plan, *diff)
	if *dryRun || len(plan.Edits) == 0 {
		return 0
	}
	if err := apply.Write(plan); err != nil {
		return applyFail(stderr, err)
	}
	if err := apply.Compile(plan.Root, plan.Dirs); err != nil {
		fmt.Fprintf(stderr, "vxaudit apply: compile check failed after the edit: %v\n", err)
		fmt.Fprintf(stderr, "the edit was NOT reverted; to undo it run: git -C %s checkout -- %s\n", plan.Root, strings.Join(plan.Files(), " "))
		return 1
	}
	fmt.Fprintln(stdout, "compile check ok")
	return 0
}

func printPlan(w io.Writer, p apply.Plan, diff bool) {
	if len(p.Edits) == 0 {
		fmt.Fprintln(w, "nothing to remove")
		return
	}
	deleted := 0
	for _, e := range p.Edits {
		if e.Delete {
			deleted++
		}
	}
	fmt.Fprintf(w, "tests removed: %d; files changed: %d (%d deleted)\n", len(p.Removed), len(p.Edits), deleted)
	for _, r := range p.Removed {
		fmt.Fprintf(w, "  %s %s\n", r.Package, r.Name)
	}
	if len(p.Unused) > 0 {
		fmt.Fprintf(w, "now unused helpers: %s\n", formatHelpers(p.Unused))
	}
	if diff {
		for _, e := range p.Edits {
			io.WriteString(w, apply.Unified(e.Rel, e.Old, e.New))
		}
	}
}

func formatHelpers(hs []apply.Helper) string {
	parts := make([]string, len(hs))
	for i, h := range hs {
		parts[i] = fmt.Sprintf("%s (%s)", h.Name, h.File)
	}
	return strings.Join(parts, ", ")
}

func applyFail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "vxaudit apply: %v\n", err)
	return 2
}
