package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/replay"
)

type replayFlags struct {
	repo       string
	commits    int
	maxBugs    int
	jobs       int
	operators  string
	timeout    time.Duration
	pinHistory int
	report     string
	mapPath    string
	out        string
}

func runReplay(args []string, stdout, stderr io.Writer) int {
	var f replayFlags
	fl := flag.NewFlagSet("replay", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&f.repo, "repo", ".", "git repository to replay the fixes of")
	fl.IntVar(&f.commits, "commits", 20, "number of fix commits that touch Go code and tests to scan")
	fl.IntVar(&f.maxBugs, "max-bugs", replay.DefaultMaxBugs, "number of witnessed bugs to check before stopping")
	fl.IntVar(&f.jobs, "jobs", replay.DefaultJobs, "parallel mutants per mutation pass")
	fl.StringVar(&f.operators, "operators", replay.DefaultOperators, "mutation operators run at each fix's commit")
	fl.DurationVar(&f.timeout, "bug-timeout", replay.DefaultBugTimeout, "time limit for checking one fix")
	fl.StringVar(&f.report, "report", "", "ignored in per-commit mode: each fix is checked by running the engine at its own commit")
	fl.StringVar(&f.mapPath, "map", "", "ignored in per-commit mode: each fix's selection is recorded at its own commit")
	fl.IntVar(&f.pinHistory, "pin-history", replay.DefaultPinHistory, "pin the regression tests of this many recent fix commits in the prune proof, 0 uses the default, negative disables")
	fl.StringVar(&f.out, "o", "replay.json", "file the replay JSON is written to")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if f.report != "" || f.mapPath != "" {
		fmt.Fprintln(stderr, "vxaudit replay: -report and -map are ignored in per-commit mode")
	}
	res, err := replay.Run(context.Background(), replay.Options{
		Repo:       f.repo,
		Commits:    f.commits,
		MaxBugs:    f.maxBugs,
		Jobs:       f.jobs,
		Operators:  f.operators,
		BugTimeout: f.timeout,
		PinHistory: f.pinHistory,
		Log:        stderr,
	})
	if err != nil {
		return replayFail(stderr, err)
	}
	if err := writeReplay(f.out, res); err != nil {
		return replayFail(stderr, err)
	}
	replay.Summarize(stderr, res)
	return 0
}

func writeReplay(path string, res replay.Result) error {
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("encode replay: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write replay: %w", err)
	}
	return nil
}

func replayFail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "vxaudit replay: %v\n", err)
	return 1
}
