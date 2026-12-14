package ci

import (
	"bytes"
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Status is the outcome of one test.
type Status string

// The outcomes of a test; flaky is a test that failed and then passed on a retry.
const (
	StatusPass  Status = "pass"
	StatusFail  Status = "fail"
	StatusSkip  Status = "skip"
	StatusFlaky Status = "flaky"
)

// TestResult is one top-level test, its time and how many attempts it took.
type TestResult struct {
	Name     string  `json:"name"`
	Status   Status  `json:"status"`
	Seconds  float64 `json:"seconds"`
	Attempts int     `json:"attempts"`
}

// PackageResult is the run of one package binary.
type PackageResult struct {
	Package  string       `json:"package"`
	Failed   bool         `json:"failed"`
	WallMS   int64        `json:"wall_ms"`
	CPUMS    int64        `json:"cpu_ms"`
	Tests    []TestResult `json:"tests"`
	Output   string       `json:"output,omitempty"`
	Retried  int          `json:"retried,omitempty"`
	Whole    bool         `json:"whole_package"`
	BuildErr string       `json:"build_error,omitempty"`
	VetErr   string       `json:"vet_error,omitempty"`
	Flaky    string       `json:"flaky_cause,omitempty"`

	noTestFiles bool
}

// RunStats is the outcome of the run stage.
type RunStats struct {
	Pass     bool            `json:"pass"`
	Tests    int             `json:"tests"`
	Failed   int             `json:"failed"`
	Flaky    int             `json:"flaky"`
	WallMS   int64           `json:"wall_ms"`
	CPUMS    int64           `json:"cpu_ms"`
	VetMS    int64           `json:"vet_ms"`
	Packages []PackageResult `json:"packages"`

	Runner       string `json:"runner,omitempty"`
	RunnerReason string `json:"runner_reason,omitempty"`
}

const outputCap = 1 << 20

var resultLine = regexp.MustCompile(`(?m)^--- (PASS|FAIL|SKIP): (\S+) \(([0-9.]+)s\)`)

// RunTests runs the binaries of the plan, packages in parallel and the ones that took longest last time first, and retries failed tests up to opts.Retries times.
func RunTests(ctx context.Context, opts Options, plan Plan, bins []Binary, known map[string]int64) RunStats {
	start := opts.Now()
	wanted := map[string][]string{}
	for _, t := range plan.Targets {
		wanted[t.Package] = t.Tests
	}
	jobs := opts.Jobs
	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	results := make([]PackageResult, len(bins))
	order := make([]int, len(bins))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return known[bins[order[a]].Package] > known[bins[order[b]].Package] })
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	for _, i := range order {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			results[i] = runPackage(ctx, opts, bins[i], wanted[bins[i].Package])
		})
	}
	wg.Wait()
	stats := RunStats{Pass: true, Packages: results}
	for _, r := range results {
		stats.CPUMS += r.CPUMS
		for _, t := range r.Tests {
			stats.Tests++
			switch t.Status {
			case StatusFail:
				stats.Failed++
			case StatusFlaky:
				stats.Flaky++
			}
		}
		if r.Flaky != "" {
			stats.Flaky++
		}
		if r.Failed {
			stats.Pass = false
		}
	}
	stats.WallMS = opts.Now().Sub(start).Milliseconds()
	return stats
}

func runPackage(ctx context.Context, opts Options, b Binary, names []string) PackageResult {
	res := PackageResult{Package: b.Package, Whole: len(names) == 0, Tests: []TestResult{}}
	if b.Error != "" {
		res.Failed, res.BuildErr = true, b.Error
		return res
	}
	if b.NoTests {
		return res
	}
	start := opts.Now()
	attempt := execBinary(ctx, opts, b, runArgs(names))
	res.CPUMS = attempt.cpu
	tests := parseTests(attempt.out)
	failing := failed(tests)
	unattributed := attempt.failed && len(failing) == 0
	res.Output = tail(attempt.out, unattributed)
	cause := failureCause(attempt.out)
	for retry := 1; retry <= opts.Retries && unattributed; retry++ {
		res.Retried = retry
		again := execBinary(ctx, opts, b, runArgs(names))
		res.CPUMS += again.cpu
		tests = parseTests(again.out)
		failing = failed(tests)
		unattributed = again.failed && len(failing) == 0
		res.Output = tail(again.out, unattributed || len(failing) > 0)
	}
	for retry := 1; retry <= opts.Retries && len(failing) > 0; retry++ {
		res.Retried = retry
		again := execBinary(ctx, opts, b, runArgs(failing))
		res.CPUMS += again.cpu
		second := parseTests(again.out)
		tests = settle(tests, second, retry)
		failing = failed(tests)
		if len(failing) > 0 {
			res.Output = tail(again.out, true)
		}
	}
	res.Tests = tests
	if res.Retried > 0 && !unattributed && len(failing) == 0 && attempt.failed && len(failed(parseTests(attempt.out))) == 0 {
		res.Flaky = cause
	}
	res.Failed = len(failing) > 0 || unattributed
	res.WallMS = opts.Now().Sub(start).Milliseconds()
	return res
}

type attempt struct {
	out    []byte
	failed bool
	cpu    int64
}

func runArgs(names []string) []string {
	args := []string{"-test.v", "-test.count=1", "-test.timeout=10m0s", "-test.paniconexit0"}
	if len(names) > 0 {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = regexp.QuoteMeta(n)
		}
		args = append(args, "-test.run=^("+strings.Join(quoted, "|")+")$")
	}
	return args
}

func execBinary(ctx context.Context, opts Options, b Binary, args []string) attempt {
	cmd := exec.CommandContext(ctx, b.Path, args...)
	cmd.Dir = b.Dir
	cmd.Env = opts.environ()
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	a := attempt{out: buf.Bytes(), failed: err != nil}
	if cmd.ProcessState != nil {
		if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
			a.cpu = (time.Duration(ru.Utime.Nano()) + time.Duration(ru.Stime.Nano())).Milliseconds()
		}
	}
	return a
}

func parseTests(out []byte) []TestResult {
	var tests []TestResult
	for _, m := range resultLine.FindAllSubmatch(out, -1) {
		secs, _ := strconv.ParseFloat(string(m[3]), 64)
		st := StatusPass
		switch string(m[1]) {
		case "FAIL":
			st = StatusFail
		case "SKIP":
			st = StatusSkip
		}
		tests = append(tests, TestResult{Name: string(m[2]), Status: st, Seconds: secs, Attempts: 1})
	}
	return tests
}

func failed(tests []TestResult) []string {
	var names []string
	for _, t := range tests {
		if t.Status == StatusFail {
			names = append(names, t.Name)
		}
	}
	return names
}

func settle(tests, again []TestResult, attempts int) []TestResult {
	byName := map[string]TestResult{}
	for _, t := range again {
		byName[t.Name] = t
	}
	for i, t := range tests {
		if t.Status != StatusFail {
			continue
		}
		tests[i].Attempts = attempts + 1
		if r, ok := byName[t.Name]; ok && r.Status != StatusFail {
			tests[i].Status = StatusFlaky
			tests[i].Seconds = r.Seconds
		}
	}
	return tests
}

func tail(out []byte, keep bool) string {
	if !keep {
		return ""
	}
	if len(out) > outputCap {
		out = out[len(out)-outputCap:]
	}
	return string(out)
}

func (s *RunStats) applyVet(failed map[string]string) {
	for i, p := range s.Packages {
		if msg, ok := failed[p.Package]; ok {
			s.Packages[i].VetErr, s.Packages[i].Failed = msg, true
			s.Pass = false
		}
	}
}

func mergeRuns(a, b RunStats) RunStats {
	out := RunStats{Pass: a.Pass && b.Pass, Tests: a.Tests + b.Tests, Failed: a.Failed + b.Failed, Flaky: a.Flaky + b.Flaky, CPUMS: a.CPUMS + b.CPUMS, WallMS: a.WallMS + b.WallMS}
	out.Packages = append(append([]PackageResult{}, a.Packages...), b.Packages...)
	return out
}

func failureCause(out []byte) string {
	switch text := string(out); {
	case strings.Contains(text, "test timed out"):
		return "timeout"
	case strings.Contains(text, "panic:"):
		return "panic"
	}
	return "exit"
}
