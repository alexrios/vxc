package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func runTrace(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o := prof.TraceOptions{Env: os.Environ(), Now: time.Now}
	var format string
	fl := flag.NewFlagSet("trace", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&o.Root, "C", ".", "module directory to run in")
	fl.StringVar(&o.Run, "run", "", "regexp of test names to trace (default all)")
	fl.StringVar(&o.Tags, "tags", "", "build tags")
	fl.StringVar(&o.Dir, "o", "", "directory for the trace files (default a new temp directory)")
	fl.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "timeout of one test process")
	fl.StringVar(&format, "format", "pretty", "pretty or json")
	if err := fl.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if format != "pretty" && format != "json" {
		fmt.Fprintf(stderr, "vxprof trace: unknown -format %q (pretty, json)\n", format)
		return 2
	}
	o.Patterns = fl.Args()
	res, err := prof.Trace(ctx, o)
	if err != nil {
		return fail(stderr, err)
	}
	if format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	writeTracePretty(stdout, res)
	return 0
}

func writeTracePretty(w io.Writer, res *prof.TraceResult) {
	for _, p := range res.Packages {
		fmt.Fprintf(w, "%s  trace %s  wall %s  gc %d\n", p.Package, p.File, p.Wall.Round(time.Millisecond), p.GCCycles)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  test\tstart\twall\tgc\tresult")
		for _, t := range p.Tests {
			result := "pass"
			if !t.Passed {
				result = "FAIL"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%d\t%s\n", t.Name, t.Start.Round(time.Microsecond), (t.End - t.Start).Round(time.Microsecond), t.GCCycles, result)
		}
		tw.Flush()
		if len(p.Missing) > 0 {
			fmt.Fprintf(w, "  without a window: %v\n", p.Missing)
		}
	}
}
