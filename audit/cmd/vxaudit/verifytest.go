package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/versatile-sh/vxc/audit/internal/gen"
	"github.com/versatile-sh/vxc/audit/report"
)

func runVerifyTest(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("verify-test", flag.ContinueOnError)
	fl.SetOutput(stderr)
	reportPath := fl.String("report", "", "JSON report that lists the mutant")
	mutant := fl.Int("mutant", 0, "id of the mutant the test must kill")
	testPath := fl.String("test", "", "candidate test file")
	root := fl.String("root", "", "module root; default is the report root")
	tags := fl.String("tags", "", "comma-separated build tags")
	if err := fl.Parse(args); err != nil {
		return parseExit(err)
	}
	if *reportPath == "" || *testPath == "" || *mutant <= 0 {
		fmt.Fprintln(stderr, "vxaudit verify-test: -report, -mutant and -test are required")
		return 2
	}
	rep, err := report.Load(*reportPath)
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit verify-test: %v\n", err)
		return 2
	}
	verdict, err := gen.VerifyFile(context.Background(), rep, *root, *tags, *mutant, *testPath)
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit verify-test: %v\n", err)
		return 2
	}
	if err := json.NewEncoder(stdout).Encode(verdict); err != nil {
		fmt.Fprintf(stderr, "vxaudit verify-test: %v\n", err)
		return 2
	}
	if !verdict.Accepted {
		return 1
	}
	return 0
}
