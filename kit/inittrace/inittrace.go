// Package inittrace measures the package initialisation of a test binary, so a tool's tests can hold its start-up work
// under a budget.
package inittrace

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// ProbeEnv is set to 1 in the environment of the binary Measure starts; its TestMain exits at once when it sees it.
const ProbeEnv = "VXC_INITTRACE_PROBE"

// Work is what every package init of a binary did, from GODEBUG=inittrace=1.
type Work struct {
	Allocs int64
	Bytes  int64
}

// Samples is how many times Measure starts the binary: a few package inits allocate one or two more than their least on some runs, and the least of Samples runs is the same on every call.
const Samples = 15

// Less reports whether a is a smaller measurement than b: fewer allocations, and on equal allocations fewer bytes, because a package init that sizes one allocation by the random hash seed (go/types does, by 16 bytes in about 1 run in 5000) leaves the allocations equal and the bytes apart.
func Less(a, b Work) bool {
	return a.Allocs < b.Allocs || (a.Allocs == b.Allocs && a.Bytes < b.Bytes)
}

// Seeded lists the package inits whose allocations depend on the random hash seed of the process, not on the binary: Parse leaves them out.
var Seeded = []string{"internal/godebug"}

// Margin is the allocations a budget keeps above the smallest count of Samples runs.
const Margin = 6

// Measure starts the test binary exe in environ plus GODEBUG=inittrace=1 and ProbeEnv=1 Samples times and returns the
// run with the fewest allocations (the fewest bytes among equals), summing every package init of it, the standard library included.
func Measure(ctx context.Context, exe string, environ []string) (Work, error) {
	var best Work
	for i := range Samples {
		w, err := measureOnce(ctx, exe, environ)
		if err != nil {
			return Work{}, err
		}
		if i == 0 || Less(w, best) {
			best = w
		}
	}
	return best, nil
}

func measureOnce(ctx context.Context, exe string, environ []string) (Work, error) {
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(slices.Clone(environ), "GODEBUG=inittrace=1", ProbeEnv+"=1")
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return Work{}, fmt.Errorf("%s: %w: %s", exe, err, errOut.String())
	}
	return Parse(errOut.Bytes())
}

// Parse sums the bytes and allocations of every "init" line of a GODEBUG=inittrace=1 trace, except those of Seeded.
func Parse(trace []byte) (Work, error) {
	var w Work
	sc := bufio.NewScanner(bytes.NewReader(trace))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 11 || f[0] != "init" || f[8] != "bytes," || f[10] != "allocs" {
			continue
		}
		if slices.Contains(Seeded, f[1]) {
			continue
		}
		b, errB := strconv.ParseInt(f[7], 10, 64)
		a, errA := strconv.ParseInt(f[9], 10, 64)
		if errB != nil || errA != nil {
			return Work{}, fmt.Errorf("inittrace: bad line %q", sc.Text())
		}
		w.Bytes += b
		w.Allocs += a
	}
	return w, sc.Err()
}
