package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/insights"
	"github.com/versatile-sh/vxc/audit/report"
)

const newTestRuns = 10

var insightFormats = map[string]bool{"pretty": true, "md": true, "json": true, "ai": true}

type insightsFlags struct {
	record   string
	store    string
	report   string
	results  string
	format   string
	newSince string
}

func runInsights(args []string, stdout, stderr io.Writer) int {
	var f insightsFlags
	fl := flag.NewFlagSet("insights", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&f.record, "record", "", "append the run of this report.json to the history store")
	fl.StringVar(&f.store, "store", filepath.Join(".vxaudit", "history.jsonl"), "history store, JSON lines, at most 200 runs")
	fl.StringVar(&f.report, "report", "", "latest report.json; proves which never-failing tests kill no unique mutant")
	fl.StringVar(&f.results, "results", "", "with -record: go test -json output of the run, for pass, fail and flaky per test")
	fl.StringVar(&f.format, "format", "pretty", "analysis output: pretty, md, json or ai")
	fl.StringVar(&f.newSince, "new-since", "", "git ref: run each Test added since it 10 times and report the flaky ones")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	switch {
	case f.record != "":
		return recordRun(f, stderr)
	case f.newSince != "":
		return checkNewTests(f.newSince, stdout, stderr)
	}
	if !insightFormats[f.format] {
		fmt.Fprintf(stderr, "vxaudit insights: unknown -format %q (pretty, md, json, ai)\n", f.format)
		return 2
	}
	return analyzeHistory(f, stdout, stderr)
}

func recordRun(f insightsFlags, stderr io.Writer) int {
	rep, err := report.Load(f.record)
	if err != nil {
		return fail(stderr, err)
	}
	outcomes := map[insights.Key]insights.Counts{}
	if f.results != "" {
		if outcomes, err = insights.ReadGoTestJSON(f.results); err != nil {
			return fail(stderr, err)
		}
	}
	run := insights.NewRun(rep, time.Now(), gitHead(), outcomes)
	if err := insights.Append(f.store, run); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func analyzeHistory(f insightsFlags, stdout, stderr io.Writer) int {
	runs, err := insights.Load(f.store)
	if err != nil {
		return fail(stderr, err)
	}
	var latest *report.Report
	if f.report != "" {
		if latest, err = report.Load(f.report); err != nil {
			return fail(stderr, err)
		}
	}
	h := insights.Analyze(runs, latest)
	if err := insights.Write(stdout, f.format, h, insights.Items(h)); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func checkNewTests(ref string, stdout, stderr io.Writer) int {
	diff, err := gitOutput("diff", "--relative", "-U0", ref, "--", "*_test.go")
	if err != nil {
		return fail(stderr, err)
	}
	tests := insights.NewTests(diff)
	if len(tests) == 0 {
		fmt.Fprintf(stdout, "no Test functions added since %s\n", ref)
		return 0
	}
	code := 0
	for _, t := range tests {
		outcome, err := repeatTest(t)
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "%s %s %s (%d runs)\n", outcome, t.Dir, t.Name, newTestRuns)
		if outcome != insights.Pass {
			code = 1
		}
	}
	return code
}

func repeatTest(t insights.NewTest) (string, error) {
	cmd := exec.Command("go", "test", "-json", "-count="+strconv.Itoa(newTestRuns), "-run", "^"+t.Name+"$", t.Dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return "", fmt.Errorf("go test %s: %w", t.Name, err)
	}
	counts, err := insights.ParseGoTestJSON(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	total := insights.Counts{}
	for _, c := range counts {
		total.Pass += c.Pass
		total.Fail += c.Fail
	}
	if total.Pass+total.Fail == 0 {
		return "", fmt.Errorf("go test %s in %s produced no result: %s", t.Name, t.Dir, strings.TrimSpace(stderr.String()))
	}
	return total.Outcome(), nil
}

func gitHead() string {
	out, err := gitOutput("rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func gitOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
