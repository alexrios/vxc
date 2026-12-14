package ci

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type goTestEvent struct {
	Action      string  `json:"Action"`
	Package     string  `json:"Package"`
	Test        string  `json:"Test"`
	Elapsed     float64 `json:"Elapsed"`
	Output      string  `json:"Output"`
	FailedBuild string  `json:"FailedBuild"`
}

type goTestOutcome struct {
	pkgs map[string]*PackageResult
	cpu  int64
}

type runnerNote struct{ name, reason string }

func runWithGoTest(ctx context.Context, opts Options, plan Plan) RunStats {
	start := opts.Now()
	var whole, restricted []string
	var names []string
	for _, t := range plan.Targets {
		if len(t.Tests) == 0 {
			whole = append(whole, t.Package)
			continue
		}
		restricted = append(restricted, t.Package)
		names = append(names, t.Tests...)
	}
	var wg sync.WaitGroup
	var a, b goTestOutcome
	note := runnerNote{name: runnerGoTest}
	if len(whole) > 0 {
		wg.Go(func() {
			var name, reason string
			a, name, reason = wholeTest(ctx, opts, whole)
			note = runnerNote{name, reason}
		})
	}
	if len(restricted) > 0 {
		wg.Go(func() { b = goTestJSON(ctx, opts, restricted, names) })
	}
	wg.Wait()
	merged := map[string]*PackageResult{}
	cpu := a.cpu + b.cpu
	for _, o := range []goTestOutcome{a, b} {
		for k, v := range o.pkgs {
			merged[k] = v
		}
	}
	for path, p := range merged {
		retryFailures(ctx, opts, p)
		_ = path
	}
	stats := RunStats{Pass: true, CPUMS: cpu, Runner: note.name, RunnerReason: note.reason, Packages: []PackageResult{}}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p := *merged[k]
		stats.Packages = append(stats.Packages, p)
		for _, t := range p.Tests {
			stats.Tests++
			switch t.Status {
			case StatusFail:
				stats.Failed++
			case StatusFlaky:
				stats.Flaky++
			}
		}
		if p.Failed {
			stats.Pass = false
		}
	}
	stats.WallMS = opts.Now().Sub(start).Milliseconds()
	return stats
}

func goTestJSON(ctx context.Context, opts Options, paths, names []string) goTestOutcome {
	args := []string{"test", "-json", "-count=1", "-timeout=10m"}
	if len(names) > 0 {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = regexp.QuoteMeta(n)
		}
		args = append(args, "-run=^("+strings.Join(uniq(quoted), "|")+")$")
	}
	if opts.NoVet {
		args = append(args, "-vet=off")
	}
	cmd := commandContext(ctx, opts, "go", append(args, paths...)...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	_ = cmd.Run()
	out := goTestOutcome{pkgs: parseGoTest(buf.Bytes())}
	if cmd.ProcessState != nil {
		if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
			out.cpu = (time.Duration(ru.Utime.Nano()) + time.Duration(ru.Stime.Nano())).Milliseconds()
		}
	}
	return out
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func parseGoTest(data []byte) map[string]*PackageResult {
	pkgs := map[string]*PackageResult{}
	outputs := map[string]*strings.Builder{}
	get := func(path string) *PackageResult {
		p, ok := pkgs[path]
		if !ok {
			p = &PackageResult{Package: path, Tests: []TestResult{}}
			pkgs[path] = p
			outputs[path] = &strings.Builder{}
		}
		return p
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		var ev goTestEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Package == "" {
			continue
		}
		p := get(ev.Package)
		if ev.Output != "" && outputs[ev.Package].Len() < outputCap {
			outputs[ev.Package].WriteString(ev.Output)
		}
		switch {
		case ev.Test == "" && (ev.Action == "pass" || ev.Action == "fail"):
			p.WallMS = int64(ev.Elapsed * 1000)
			p.Failed = ev.Action == "fail"
			if ev.FailedBuild != "" {
				p.BuildErr = strings.TrimSpace(outputs[ev.Package].String())
			}
		case ev.Test != "" && !strings.Contains(ev.Test, "/"):
			st := map[string]Status{"pass": StatusPass, "fail": StatusFail, "skip": StatusSkip}[ev.Action]
			if st != "" {
				p.Tests = append(p.Tests, TestResult{Name: ev.Test, Status: st, Seconds: ev.Elapsed, Attempts: 1})
			}
		}
	}
	for path, p := range pkgs {
		if !p.Failed && len(p.Tests) == 0 && strings.Contains(outputs[path].String(), "[no test files]") {
			p.noTestFiles = true
		}
		if p.Failed || hasFailing(p.Tests) {
			p.Output = outputs[path].String()
			if len(p.Output) > outputCap {
				p.Output = p.Output[len(p.Output)-outputCap:]
			}
		}
	}
	return pkgs
}

func hasFailing(tests []TestResult) bool {
	for _, t := range tests {
		if t.Status == StatusFail {
			return true
		}
	}
	return false
}

func retryFailures(ctx context.Context, opts Options, p *PackageResult) {
	failing := failed(p.Tests)
	if p.BuildErr != "" || len(failing) == 0 {
		return
	}
	for retry := 1; retry <= opts.Retries && len(failing) > 0; retry++ {
		p.Retried = retry
		again := goTestJSON(ctx, opts, []string{p.Package}, failing)
		second := again.pkgs[p.Package]
		if second == nil {
			break
		}
		p.CPUMS += again.cpu
		p.Tests = settle(p.Tests, second.Tests, retry)
		failing = failed(p.Tests)
	}
	p.Failed = len(failing) > 0
}
