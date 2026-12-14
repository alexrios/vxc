package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	"github.com/versatile-sh/vxc/audit/internal/compare"
	"github.com/versatile-sh/vxc/audit/report"
)

type compareOptions struct {
	before    string
	after     string
	format    string
	failWorse bool
}

var compareFormats = []string{"pretty", "md", "ai", "json"}

func parseCompareFlags(args []string, stderr io.Writer) (compareOptions, error) {
	var o compareOptions
	fs := flag.NewFlagSet("vxaudit compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.format, "format", "pretty", "pretty, md, ai or json")
	fs.BoolVar(&o.failWorse, "fail-worse", true, "exit 1 when the after report is worse on score or findings")
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return o, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(positional) != 2 {
		return o, errors.New("compare: want before.json and after.json")
	}
	if !slices.Contains(compareFormats, o.format) {
		return o, fmt.Errorf("-format %q: want pretty, md, ai or json", o.format)
	}
	o.before, o.after = positional[0], positional[1]
	return o, nil
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	o, err := parseCompareFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return fail(stderr, err)
	}
	before, err := report.Load(o.before)
	if err != nil {
		return fail(stderr, err)
	}
	after, err := report.Load(o.after)
	if err != nil {
		return fail(stderr, err)
	}
	res := compare.Compare(before, after)
	if err := compare.Write(stdout, o.format, res); err != nil {
		return fail(stderr, err)
	}
	if o.failWorse && res.Worse() {
		return 1
	}
	return 0
}
