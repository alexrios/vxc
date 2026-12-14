// Package intrange is vxc's port of the intrange linter: it reports for loops that can range over an integer.
package intrange

import (
	"math"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer is intrange with the Go 1.22 gate of the hosted check: a module older than 1.22 is not checked.
var Analyzer = gated()

func gated() *analysis.Analyzer {
	a := *base
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		if pass.Module != nil && goMinor(pass.Module.GoVersion) < 22 {
			return nil, nil
		}
		return run(pass)
	}
	return &a
}

func goMinor(version string) int {
	parts := strings.Split(version, ".")
	if len(parts) < 2 || parts[0] != "1" {
		return math.MaxInt
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return math.MaxInt
	}
	return minor
}
