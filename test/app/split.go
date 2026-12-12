package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/cost"
	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	splitMinSeconds  = 1.0
	splitPerProcess  = 0.5
	splitMaxMakespan = 0.75

	autoSplitMinSeconds = 2.0
	autoSplitMaxCPU     = 0.5
	autoSplitMax        = 8
)

var splitBlockers = []string{"-test.run=", "-test.skip=", "-test.shuffle=", "-test.bench=", "-test.fuzz="}

func splitParts(ctx context.Context, book *cost.Book, p *load.Package, bin string, rf goFlags) [][]string {
	if rf.split == 0 || rf.split == 1 || len(rf.runs) > 0 || rf.cover.on {
		return nil
	}
	for _, a := range rf.test {
		if slices.ContainsFunc(splitBlockers, func(b string) bool { return strings.HasPrefix(a, b) }) {
			return nil
		}
	}
	if prior, ok := book.Get(p.ImportPath); ok && (prior.SplitFailed || prior.FailedKey != "") {
		return nil
	}
	costs := book.TopLevelSeconds(p.ImportPath)
	total := 0.0
	for _, s := range costs {
		total += s
	}
	limit := rf.split
	if limit < 0 {
		prior, _ := book.Get(p.ImportPath)
		if limit = autoSplitLimit(prior, total); limit == 0 {
			return nil
		}
	}
	if total < splitMinSeconds || hasTestMain(p) {
		return nil
	}
	cmd := command(ctx, p.Dir, bin, "-test.list=.*")
	cmd.Env = append(cmd.Environ(), rf.env...)
	listed, err := cmd.Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, n := range strings.Fields(string(listed)) {
		if strings.HasPrefix(n, "Test") || strings.HasPrefix(n, "Example") || strings.HasPrefix(n, "Fuzz") {
			names = append(names, n)
		}
	}
	k := min(limit, int(math.Ceil(total/splitPerProcess)), len(names))
	if k < 2 {
		return nil
	}
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case costs[a] > costs[b]:
			return -1
		case costs[a] < costs[b]:
			return 1
		}
		return 0
	})
	parts, sums := make([][]string, k), make([]float64, k)
	for _, n := range names {
		i := slices.Index(sums, slices.Min(sums))
		parts[i], sums[i] = append(parts[i], n), sums[i]+costs[n]
	}
	if slices.Max(sums) > splitMaxMakespan*total {
		return nil
	}
	return slices.DeleteFunc(parts, func(g []string) bool { return len(g) == 0 })
}

type splitFlag int

func (f *splitFlag) String() string {
	switch {
	case f == nil || *f == 0:
		return "0"
	case *f < 0:
		return "auto"
	}
	return strconv.Itoa(int(*f))
}

func (f *splitFlag) Set(s string) error {
	if s == "auto" {
		*f = -1
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return fmt.Errorf("-split takes auto, 0 or a process count")
	}
	*f = splitFlag(n)
	return nil
}

func autoSplitLimit(e cost.Entry, total float64) int {
	if e.CPUSeconds <= 0 || e.Seconds <= 0 || total < autoSplitMinSeconds || e.CPUSeconds > autoSplitMaxCPU*e.Seconds {
		return 0
	}
	return autoSplitMax
}

func hasTestMain(p *load.Package) bool {
	for _, f := range slices.Concat(p.TestGoFiles, p.XTestGoFiles) {
		if b, err := os.ReadFile(filepath.Clean(filepath.Join(p.Dir, f))); err != nil || bytes.Contains(b, []byte("func TestMain(")) {
			return true
		}
	}
	return false
}

func runPattern(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = regexp.QuoteMeta(n)
	}
	return "^(" + strings.Join(q, "|") + ")$"
}

func splitConverted(conv converter, pkg, logf string, parts [][]string, newCmd func(log, run string) *exec.Cmd, quiet *bool, killNote func(error) string, out *bytes.Buffer) (*exec.Cmd, error) {
	outs, cmds, errs, quiets := make([]bytes.Buffer, len(parts)), make([]*exec.Cmd, len(parts)), make([]error, len(parts)), make([]bool, len(parts))
	var wg recovery.Group
	for i := range parts {
		wg.Spawn(func() {
			mk := func() *exec.Cmd { return newCmd(logf+"."+strconv.Itoa(i), runPattern(parts[i])) }
			plain := observe(&quiets[i])
			cmds[i], errs[i] = converted(conv, mk, pkg, &outs[i], plain, plain, killNote)
		})
	}
	wg.Wait()
	*quiet = !slices.Contains(quiets, false)
	var logs []byte
	for i := range parts {
		part, _ := os.ReadFile(filepath.Clean(logf + "." + strconv.Itoa(i)))
		logs = append(logs, part...)
		_ = os.Remove(filepath.Clean(logf + "." + strconv.Itoa(i)))
	}
	for i, err := range errs {
		if err != nil {
			return cmds[i], err
		}
	}
	_ = os.WriteFile(filepath.Clean(logf), logs, 0o600)
	started, longest := false, cmds[0]
	for i := range parts {
		for line := range bytes.SplitSeq(outs[i].Bytes(), []byte("\n")) {
			if len(line) == 0 || packageFrame(line, &started) {
				continue
			}
			out.Write(line)
			out.WriteByte('\n')
		}
		if cmds[i].ProcessState != nil && (longest.ProcessState == nil || cmds[i].ProcessState.UserTime() > longest.ProcessState.UserTime()) {
			longest = cmds[i]
		}
	}
	return longest, nil
}

func packageFrame(line []byte, started *bool) bool {
	var e event
	if json.Unmarshal(line, &e) != nil || e.Test != "" {
		return false
	}
	switch e.Action {
	case "start":
		first := !*started
		*started = true
		return !first
	case "pass", "fail", "skip":
		return true
	case "output":
		return e.Output == "PASS\n" || strings.HasPrefix(e.Output, "ok  \t")
	}
	return false
}
