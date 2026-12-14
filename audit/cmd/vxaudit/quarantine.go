package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/insights"
)

const defaultQuarantineDays = 30

var quarantineVerbs = map[string]bool{"add": true, "remove": true, "list": true, "run": true}

func runQuarantine(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || !quarantineVerbs[args[0]] {
		fmt.Fprintln(stderr, "vxaudit quarantine: give one of add, remove, list, run")
		return 2
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "add":
		return quarantineAdd(rest, stderr)
	case "remove":
		return quarantineRemove(rest, stderr)
	case "list":
		return quarantineList(rest, stdout, stderr)
	}
	return quarantineRun(rest, stdout, stderr)
}

func quarantineFlags(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	fl := flag.NewFlagSet("quarantine "+name, flag.ContinueOnError)
	fl.SetOutput(stderr)
	file := fl.String("file", insights.QuarantineFile, "quarantine file")
	return fl, file
}

func quarantineAdd(args []string, stderr io.Writer) int {
	fl, file := quarantineFlags("add", stderr)
	pkg := fl.String("package", "", "import path of the test's package")
	test := fl.String("test", "", "test function name, for example TestLedger")
	reason := fl.String("reason", "", "why it is quarantined")
	owner := fl.String("owner", "", "who fixes it")
	expires := fl.String("expires", "", "last day in quarantine, YYYY-MM-DD (default 30 days from now)")
	fromInsights := fl.String("from-insights", "", "history store: quarantine every flaky test it shows")
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	day := *expires
	if day == "" {
		day = insights.DefaultExpiry(time.Now(), defaultQuarantineDays)
	}
	entries := []insights.Entry{{Package: *pkg, Test: *test, Reason: *reason, Owner: *owner, Expires: day}}
	if *fromInsights != "" {
		runs, err := insights.Load(*fromInsights)
		if err != nil {
			return fail(stderr, err)
		}
		entries = insights.FromFlaky(insights.Analyze(runs, nil).Flaky, *owner, *reason, day)
	}
	q, err := insights.LoadQuarantine(*file)
	if err != nil {
		return fail(stderr, err)
	}
	for _, e := range entries {
		if err := e.Validate(); err != nil {
			return fail(stderr, err)
		}
		q = q.Add(e)
	}
	if err := insights.SaveQuarantine(*file, q); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stderr, "vxaudit quarantine: %d test(s) quarantined until %s in %s\n", len(entries), day, *file)
	return 0
}

func quarantineRemove(args []string, stderr io.Writer) int {
	fl, file := quarantineFlags("remove", stderr)
	pkg := fl.String("package", "", "package of the test; empty removes it in every package")
	test := fl.String("test", "", "test function name")
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	if *test == "" {
		fmt.Fprintln(stderr, "vxaudit quarantine remove: -test is required")
		return 2
	}
	q, err := insights.LoadQuarantine(*file)
	if err != nil {
		return fail(stderr, err)
	}
	next, dropped := q.Remove(*pkg, *test)
	if dropped == 0 {
		fmt.Fprintf(stderr, "vxaudit quarantine: no entry for %s in %s\n", *test, *file)
		return 1
	}
	if err := insights.SaveQuarantine(*file, next); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func quarantineList(args []string, stdout, stderr io.Writer) int {
	fl, file := quarantineFlags("list", stderr)
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	q, err := insights.LoadQuarantine(*file)
	if err != nil {
		return fail(stderr, err)
	}
	active, expired, err := q.Split(time.Now())
	if err != nil {
		return fail(stderr, err)
	}
	for _, e := range active {
		fmt.Fprintf(stdout, "active\t%s\t%s\t%s\t%s\t%s\n", e.Expires, e.Package, e.Test, e.Owner, e.Reason)
	}
	for _, e := range expired {
		fmt.Fprintf(stdout, "expired\t%s\t%s\t%s\t%s\t%s\n", e.Expires, e.Package, e.Test, e.Owner, e.Reason)
	}
	return 0
}

func quarantineRun(args []string, stdout, stderr io.Writer) int {
	fl, file := quarantineFlags("run", stderr)
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	q, err := insights.LoadQuarantine(*file)
	if err != nil {
		return fail(stderr, err)
	}
	active, expired, err := q.Split(time.Now())
	if err != nil {
		return fail(stderr, err)
	}
	if len(expired) > 0 {
		for _, e := range expired {
			fmt.Fprintf(stderr, "vxaudit quarantine: expired %s: %s %s (owner %s, %s)\n", e.Expires, e.Package, e.Test, e.Owner, e.Reason)
		}
		return 1
	}
	fmt.Fprintln(stdout, insights.SkipPattern(active))
	return 0
}

func parseExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}
