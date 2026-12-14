// Package testenv holds the few functions of x/tools internal/testenv that the copied tests call.
package testenv

import (
	"fmt"
	"go/build"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// Go1Point returns the minor version of the running Go toolchain, read from the release tags so that a devel toolchain counts as the release it is building.
func Go1Point() int {
	n, ok := releasePoint(build.Default.ReleaseTags)
	if !ok {
		panic("bad release tags")
	}
	return n
}

func releasePoint(tags []string) (int, bool) {
	for i := len(tags) - 1; i >= 0; i-- {
		var v int
		if _, err := fmt.Sscanf(tags[i], "go1.%d", &v); err == nil {
			return v, true
		}
	}
	return 0, false
}

// NeedsGo1Point fails the test when the running Go toolchain is older than 1.x.
func NeedsGo1Point(tb testing.TB, x int) {
	tb.Helper()
	if Go1Point() < x {
		tb.Fatalf("running Go version %q is older than the required 1.%d", runtime.Version(), x)
	}
}

// NeedsGoBuild fails the test when the go tool is not on the path.
func NeedsGoBuild(tb testing.TB) {
	tb.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		tb.Fatal("the go tool is not available")
	}
}

// NeedsGoPackages fails the test when go/packages cannot run.
func NeedsGoPackages(tb testing.TB) {
	tb.Helper()
	NeedsGoBuild(tb)
}

// NeedsDefaultImporter fails the test when the default importer cannot find the standard library.
func NeedsDefaultImporter(tb testing.TB) {
	tb.Helper()
	NeedsGoBuild(tb)
}

// NeedsGoCommand1Point fails the test unless the go command reports version 1.x or later.
func NeedsGoCommand1Point(tb testing.TB, x int) {
	tb.Helper()
	out, err := exec.CommandContext(tb.Context(), "go", "env", "GOVERSION").Output()
	if err != nil {
		tb.Fatalf("the go command is not available: %v", err)
	}
	var v int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "go1.%d", &v); err != nil {
		tb.Fatalf("unreadable go command version %q", out)
	}
	if v < x {
		tb.Fatalf("the go command is older than 1.%d", x)
	}
}

// NeedsGoExperiment fails the test: the kept tests ask for an experiment on Go 1.23 only.
func NeedsGoExperiment(tb testing.TB, flag string) {
	tb.Helper()
	tb.Fatalf("GOEXPERIMENT=%s is not supported by the vxc test environment", flag)
}
