package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/insights"
	"github.com/versatile-sh/vxc/audit/internal/runhistory"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

type selectFlags struct {
	record  bool
	out     string
	mapPath string
	since   string
	format  string
	report  string
	levers  string
	measure int
	runs    int
	every   int
	prune   string
	sets    string
	history string
	observe string
}

func runSelect(args []string, stdout, stderr io.Writer) int {
	var f selectFlags
	fl := flag.NewFlagSet("select", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.BoolVar(&f.record, "record", false, "record the test impact map of the module instead of selecting")
	fl.StringVar(&f.out, "o", "map.json", "with -record: file the map is written to")
	fl.StringVar(&f.mapPath, "map", "", "test impact map to select from")
	fl.StringVar(&f.since, "since", "", "git ref the changes are measured from")
	fl.StringVar(&f.format, "format", "list", "selection output: list or go-test")
	fl.StringVar(&f.report, "report", "", "also write the JSON selection report to this file")
	fl.StringVar(&f.levers, "levers", "none", "refinements of the selection: a comma list of dead, decl, nongo, or all or none")
	fl.IntVar(&f.measure, "measure", 0, "measure the selection savings over the last N Go commits of the repository instead of selecting")
	fl.IntVar(&f.runs, "runs", 3, "with -measure: timed runs per way of running the suite")
	fl.IntVar(&f.every, "map-every", 5, "with -measure: commits that share one recorded map")
	fl.StringVar(&f.prune, "prune", "", "with -measure: JSON report of a proven prune whose removed tests are dropped from the selection")
	fl.StringVar(&f.sets, "lever-sets", "none;dead;decl;nongo", "with -measure: lever sets checked for misses, ';' separated; the timed set is -levers")
	fl.StringVar(&f.history, "history", "", "run history file: quarantine marks on the selection, and the store -observe updates")
	fl.StringVar(&f.observe, "observe", "", "go test -json output of a finished run: record it in -history and exit 1 only on a failure that is not quarantined")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	patterns := fl.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	dir, err := os.Getwd()
	if err != nil {
		return selectFail(stderr, err)
	}
	if f.observe != "" {
		return observeRun(context.Background(), dir, patterns, f, stderr)
	}
	if f.measure > 0 {
		return measureHistory(context.Background(), dir, patterns, f, stdout, stderr)
	}
	if f.record {
		return recordMap(context.Background(), dir, patterns, f.out, stderr)
	}
	if f.mapPath == "" {
		fmt.Fprintln(stderr, "vxaudit select: -map is required (or -record)")
		return 2
	}
	if f.since == "" {
		fmt.Fprintln(stderr, "vxaudit select: -since is required")
		return 2
	}
	return selectTests(context.Background(), dir, patterns, f, stdout, stderr)
}

func recordMap(ctx context.Context, dir string, patterns []string, out string, stderr io.Writer) int {
	m, err := selecttest.Record(ctx, dir, patterns)
	if err != nil {
		return selectFail(stderr, err)
	}
	if err := selecttest.Save(out, m); err != nil {
		return selectFail(stderr, err)
	}
	fmt.Fprintf(stderr, "recorded %d packages to %s\n", len(m.Packages), out)
	return 0
}

func selectTests(ctx context.Context, dir string, patterns []string, f selectFlags, stdout, stderr io.Writer) int {
	m, err := selecttest.Load(f.mapPath)
	if err != nil {
		return selectFail(stderr, err)
	}
	lv, err := selecttest.ParseLevers(f.levers)
	if err != nil {
		return selectFail(stderr, err)
	}
	res, err := selecttest.SelectWith(ctx, dir, m, f.since, patterns, lv)
	if err != nil {
		return selectFail(stderr, err)
	}
	err = markQuarantined(res, f, stderr)
	if err != nil {
		return selectFail(stderr, err)
	}
	text, err := selecttest.Format(res, f.format)
	if err != nil {
		return selectFail(stderr, err)
	}
	fmt.Fprint(stdout, text)
	fmt.Fprintf(stderr, "selected %d of %d tests\n", res.Selected, res.Total)
	if f.report != "" {
		if err := writeSelectReport(f.report, res); err != nil {
			return selectFail(stderr, err)
		}
	}
	return 0
}

func writeSelectReport(path string, res selecttest.Result) error {
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

func selectFail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "vxaudit select: %v\n", err)
	return 1
}

func measureHistory(ctx context.Context, dir string, patterns []string, f selectFlags, stdout, stderr io.Writer) int {
	timed, err := selecttest.ParseLevers(f.levers)
	if err != nil {
		return selectFail(stderr, err)
	}
	var configs []selecttest.Levers
	for _, set := range strings.Split(f.sets, ";") {
		lv, err := selecttest.ParseLevers(set)
		if err != nil {
			return selectFail(stderr, err)
		}
		configs = append(configs, lv)
	}
	m, err := selecttest.Measure(ctx, dir, selecttest.MeasureOptions{
		Commits: f.measure, Runs: f.runs, MapEvery: f.every, Prune: f.prune,
		Patterns: patterns, Configs: configs, Timed: timed, Log: stderr,
		Progress: func(m selecttest.Measurement) { _ = writeMeasurement(f.report, m) },
	})
	if err != nil {
		return selectFail(stderr, err)
	}
	if err := writeMeasurement(f.report, m); err != nil {
		return selectFail(stderr, err)
	}
	fmt.Fprint(stdout, selecttest.Summarize(filepath.Base(dir), m))
	return 0
}

func writeMeasurement(path string, m selecttest.Measurement) error {
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encode measurement: %w", err)
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func markQuarantined(res selecttest.Result, f selectFlags, stderr io.Writer) error {
	if f.history == "" {
		return nil
	}
	store, err := runhistory.Load(f.history)
	if err != nil {
		return err
	}
	var flaky []insights.Key
	for _, c := range res.Tests {
		if store.Flaky(c.Package, c.Name) {
			flaky = append(flaky, insights.Key{Package: c.Package, Name: c.Name})
		}
	}
	if len(flaky) > 0 {
		fmt.Fprintf(stderr, "QUARANTINED in this selection (they run, a failure does not gate): %d\n", len(flaky))
		for _, k := range flaky {
			fmt.Fprintf(stderr, "  %s.%s\n", k.Package, k.Name)
		}
	}
	return nil
}

func observeRun(ctx context.Context, dir string, patterns []string, f selectFlags, stderr io.Writer) int {
	if f.history == "" {
		fmt.Fprintln(stderr, "vxaudit select: -observe needs -history")
		return 2
	}
	stream, err := os.ReadFile(f.observe)
	if err != nil {
		return selectFail(stderr, err)
	}
	outcomes, err := insights.ParseGoTestJSON(bytes.NewReader(stream))
	if err != nil {
		return selectFail(stderr, err)
	}
	hashes, err := selecttest.PackageHashes(ctx, dir, patterns)
	if err != nil {
		return selectFail(stderr, err)
	}
	store, err := runhistory.Load(f.history)
	if err != nil {
		return selectFail(stderr, err)
	}
	store.Observe(hashes, outcomes)
	if err := runhistory.Save(f.history, store); err != nil {
		return selectFail(stderr, err)
	}
	verdict, err := store.Judge(stream)
	if err != nil {
		return selectFail(stderr, err)
	}
	fmt.Fprint(stderr, runhistory.Report(verdict.Quarantined))
	for _, k := range verdict.Gating {
		fmt.Fprintf(stderr, "FAIL %s.%s\n", k.Package, k.Name)
	}
	for _, p := range verdict.Broken {
		fmt.Fprintf(stderr, "FAIL package %s: failed without a failing test\n", p)
	}
	if !verdict.Pass() {
		return 1
	}
	return 0
}
