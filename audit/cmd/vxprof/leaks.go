package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func runLeaks(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var o prof.Options
	var asJSON bool
	fl := flag.NewFlagSet("leaks", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&o.Root, "C", ".", "module directory to run in")
	fl.StringVar(&o.Run, "run", "", "regexp of test names to include")
	fl.StringVar(&o.Tags, "tags", "", "build tags")
	fl.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "timeout of one test process")
	fl.BoolVar(&asJSON, "json", false, "write JSON instead of one line per test")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	o.Patterns = fl.Args()
	leaks, err := prof.ProfileLeaks(ctx, o)
	if err != nil {
		return fail(stderr, err)
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(leaks); err != nil {
			return fail(stderr, err)
		}
		return leaksExit(leaks)
	}
	writeLeaks(stdout, leaks)
	return leaksExit(leaks)
}

func leaksExit(leaks []prof.Leak) int {
	for _, l := range leaks {
		if l.Flagged {
			return 1
		}
	}
	return 0
}

func writeLeaks(w io.Writer, leaks []prof.Leak) {
	for _, l := range leaks {
		status := "ok  "
		if l.Flagged {
			status = "LEAK"
		} else if l.Retained {
			status = "RETN"
		}
		approx := ""
		if l.Approx {
			approx = "  approx (parallel)"
		}
		fmt.Fprintf(w, "%s %s.%s  goroutines %d  retained %d KiB%s", status, l.Package, l.Name, l.Goroutines, l.RetainedBytes>>10, approx)
		if l.TopCreator != "" {
			fmt.Fprintf(w, "  created at %s", l.TopCreator)
		}
		fmt.Fprintln(w)
	}
}
