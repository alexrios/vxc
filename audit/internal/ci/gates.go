package ci

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	ruleNewTestKillsNothing = "VXA403"
	ruleTestSlower          = "VXA404"
	timesFile               = "times.json"
)

var (
	addedTest = regexp.MustCompile(`^\+func ((?:Test|Fuzz)\w*)\(`)
	diffFile  = regexp.MustCompile(`^\+\+\+ b/(.+_test\.go)$`)
)

// AddedTests returns the top-level tests the diff since base adds, as "package.Name".
func AddedTests(ctx context.Context, opts Options, pkgs []golist.Package) (map[string]bool, error) {
	out, err := goGit(ctx, opts, "diff", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--relative", opts.Base, "--", "*_test.go")
	if err != nil {
		return nil, err
	}
	dirs := map[string]string{}
	for _, p := range pkgs {
		if rel, err := filepath.Rel(opts.Dir, p.Dir); err == nil {
			dirs[filepath.ToSlash(rel)] = p.ImportPath
		}
	}
	added := map[string]bool{}
	file := ""
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := diffFile.FindStringSubmatch(line); m != nil {
			file = m[1]
			continue
		}
		if m := addedTest.FindStringSubmatch(line); m != nil && file != "" {
			if pkg, ok := dirs[path.Dir(file)]; ok {
				added[pkg+"."+m[1]] = true
			}
		}
	}
	return added, nil
}

// NewTestFindings flags each added test that covers mutated code and kills none of its mutants.
func NewTestFindings(added map[string]bool, m *report.Mutation, dirs map[string]string) []report.Finding {
	out := []report.Finding{}
	if m == nil {
		return out
	}
	for _, t := range m.Tests {
		if !added[t.Package+"."+t.Name] || t.Covers == 0 || t.Kills > 0 {
			continue
		}
		file, line := locate(dirs[t.Package], t.Name)
		out = append(out, report.Finding{
			Rule: ruleNewTestKillsNothing, Name: "new-test-kills-nothing", Severity: report.Warning, File: file, Line: line, Test: t.Name,
			Message: fmt.Sprintf("%s is new, covers %d mutants of the changed code and kills none", t.Name, t.Covers),
			Hint:    "Assert on the behaviour the change adds: a test that cannot fail on a fault protects nothing.",
		})
	}
	return out
}

// Times is the baseline of seconds per test, keyed by "package.Name".
type Times map[string]float64

// LoadTimes reads the baseline stored in the cache; a missing file is an empty baseline.
func LoadTimes(cacheDir string) (Times, error) {
	data, err := os.ReadFile(filepath.Join(cacheDir, timesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Times{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read times: %w", err)
	}
	var t Times
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("decode times: %w", err)
	}
	return t, nil
}

// SaveTimes stores the seconds of every test that passed in r, keeping the earlier baseline for tests that did not run.
func SaveTimes(cacheDir string, base Times, r *Result) error {
	next := Times{}
	for k, v := range base {
		next[k] = v
	}
	for _, p := range r.Run.Packages {
		for _, t := range p.Tests {
			if t.Status == StatusPass {
				next[p.Package+"."+t.Name] = t.Seconds
			}
		}
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("encode times: %w", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return fmt.Errorf("cache dir: %w", err)
	}
	return os.WriteFile(filepath.Join(cacheDir, timesFile), append(data, '\n'), 0o644)
}

// BudgetFindings flags each passing test that ran more than factor times its baseline and more than minSeconds slower.
func BudgetFindings(r *Result, base Times, factor, minSeconds float64, dirs map[string]string) []report.Finding {
	out := []report.Finding{}
	if factor <= 0 || len(base) == 0 {
		return out
	}
	for _, p := range r.Run.Packages {
		for _, t := range p.Tests {
			was, ok := base[p.Package+"."+t.Name]
			if !ok || t.Status != StatusPass || t.Seconds < was*factor || t.Seconds-was < minSeconds {
				continue
			}
			file, line := locate(dirs[p.Package], t.Name)
			out = append(out, report.Finding{
				Rule: ruleTestSlower, Name: "test-slower-than-baseline", Severity: report.Warning, File: file, Line: line, Test: t.Name,
				Message: fmt.Sprintf("%s took %.2fs against a baseline of %.2fs", t.Name, t.Seconds, was),
				Hint:    "Find what the change added to this test's path, or raise the baseline on purpose.",
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Test < out[j].Test })
	return out
}

func goGit(ctx context.Context, opts Options, args ...string) ([]byte, error) {
	cmd := commandContext(ctx, opts, "git", args...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args[:1], " "), err)
	}
	return out, nil
}
