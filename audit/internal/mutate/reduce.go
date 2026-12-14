package mutate

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	bisectSlack     = 4
	maxAloneRuns    = 5
	maxBrokenRounds = 3
	inconclusive    = "bisection inconclusive: restored every removed test of the package"
	providerAsked   = "a kept test fails without it in the reduced suite"
)

var errBudget = errors.New("bisection budget exhausted")

var failedTest = regexp.MustCompile(`(?m)^--- FAIL: (\S+)`)

type reduction struct {
	kept       []testID
	verified   bool
	restored   []report.Restored
	dependents []report.OrderDependent
	reasons    []string
}

type reducer struct {
	m       *modRun
	p       *pkgRun
	removed []string
	broken  []string
	memo    map[string]bool
	runs    int
	budget  int
}

func (m *modRun) reduce(ctx context.Context, kept []testID) (reduction, error) {
	red := reduction{kept: kept, verified: true}
	keep := toIDSet(kept)
	for _, p := range m.pkgs {
		removed := m.removedTests(p, keep)
		if len(removed) == 0 {
			continue
		}
		r := &reducer{m: m, p: p, removed: removed, memo: map[string]bool{}, budget: bits.Len(uint(len(removed))) + bisectSlack}
		reason, err := r.reducePackage(ctx, &red)
		if err != nil {
			return reduction{}, err
		}
		if reason != "" {
			red.reasons = append(red.reasons, reason)
		}
		red.verified = red.verified && reason == ""
	}
	for _, r := range red.restored {
		red.kept = append(red.kept, testID{Pkg: r.Package, Name: r.Name})
	}
	return red, nil
}

func (m *modRun) removedTests(p *pkgRun, keep map[testID]bool) []string {
	byName := map[string]report.TestResult{}
	for _, t := range p.tests {
		byName[t.Name] = t
	}
	var removed []string
	for _, in := range p.infos {
		if !keep[testID{Pkg: p.pkg.ImportPath, Name: in.Name}] && m.removable(p, byName[in.Name]) {
			removed = append(removed, in.Name)
		}
	}
	return removed
}

func (r *reducer) suite(restore []string) []string {
	var names []string
	for _, in := range r.p.infos {
		if slices.Contains(r.broken, in.Name) || (slices.Contains(r.removed, in.Name) && !slices.Contains(restore, in.Name)) {
			continue
		}
		names = append(names, in.Name)
	}
	return names
}

func (r *reducer) execute(ctx context.Context, names []string) (cmdResult, error) {
	st := stage{pkg: r.p, names: names}
	res := runBinary(ctx, r.p.pkg.Dir, childEnv(r.m.opts.Env, engine.MutantEnv+"=0"), r.m.timeout(st), r.p.mutBinary,
		"-test.count=1", "-test.run", quoteNames(names))
	r.p.result.Executions++
	return res, res.Err
}

func (r *reducer) reducePackage(ctx context.Context, red *reduction) (string, error) {
	res, err := r.execute(ctx, r.suite(nil))
	if err != nil || (!res.Failed && !res.TimedOut) {
		return "", err
	}
	if reason, err := r.settleFullSuite(ctx); err != nil || reason != "" {
		return reason, err
	}
	if len(r.broken) > 0 {
		if res, err = r.execute(ctx, r.suite(nil)); err != nil || (!res.Failed && !res.TimedOut) {
			return "", err
		}
	}
	dependents := r.failedNames(res)
	if len(dependents) == 0 {
		return fmt.Sprintf("%s: the reduced suite fails without naming a test (%s)", r.p.pkg.ImportPath, outcomeLine(res)), nil
	}
	providers, reason := r.findProviders(ctx)
	for _, name := range providers {
		red.restored = append(red.restored, report.Restored{Package: r.p.pkg.ImportPath, Name: name, ProviderFor: strings.Join(dependents, ", "), Reason: reason})
	}
	for i, dep := range dependents {
		red.dependents = append(red.dependents, r.dependent(ctx, dep, providers, reason, i < maxAloneRuns))
	}
	return "", nil
}

func (r *reducer) settleFullSuite(ctx context.Context) (string, error) {
	pkg := r.p.pkg.ImportPath
	for range maxBrokenRounds {
		full, err := r.execute(ctx, r.suite(r.removed))
		if err != nil || (!full.Failed && !full.TimedOut) {
			return "", err
		}
		failing := failedIn(full)
		if len(failing) == 0 {
			return fmt.Sprintf("%s: the full suite fails without naming a test (%s)", pkg, outcomeLine(full)), nil
		}
		for _, name := range failing {
			if !r.p.failed(name) {
				return fmt.Sprintf("%s: %s passes alone but fails in the full suite", pkg, name), nil
			}
			r.broken = append(r.broken, name)
		}
	}
	return fmt.Sprintf("%s: the full suite keeps failing after excluding %s", pkg, strings.Join(r.broken, ", ")), nil
}

const maxReasonTests = 5

func outcomeLine(res cmdResult) string {
	if res.TimedOut {
		return "timed out"
	}
	var names []string
	for _, match := range failedTest.FindAllSubmatch(res.Out, -1) {
		names = append(names, string(match[1]))
	}
	if len(names) > maxReasonTests {
		names = append(names[:maxReasonTests], "...")
	}
	if len(names) > 0 {
		return "failing: " + strings.Join(names, ", ")
	}
	return engine.FirstErrorLine(res.Out)
}

func (r *reducer) failedNames(res cmdResult) []string {
	return slices.DeleteFunc(failedIn(res), func(name string) bool { return slices.Contains(r.removed, name) })
}

func failedIn(res cmdResult) []string {
	var names []string
	for _, match := range failedTest.FindAllSubmatch(res.Out, -1) {
		if name := string(match[1]); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func (r *reducer) findProviders(ctx context.Context) ([]string, string) {
	set, err := r.minimize(ctx, r.removed, nil)
	if err == nil && len(set) > 0 {
		if ok, err := r.passes(ctx, set); err == nil && ok {
			return set, providerAsked
		}
	}
	return slices.Clone(r.removed), inconclusive
}

func (r *reducer) minimize(ctx context.Context, cands, base []string) ([]string, error) {
	if len(cands) <= 1 {
		return cands, nil
	}
	a, b := cands[:len(cands)/2], cands[len(cands)/2:]
	for _, half := range [][]string{a, b} {
		ok, err := r.passes(ctx, slices.Concat(base, half))
		if err != nil {
			return nil, err
		}
		if ok {
			return r.minimize(ctx, half, base)
		}
	}
	ma, err := r.minimize(ctx, a, slices.Concat(base, b))
	if err != nil {
		return nil, err
	}
	ok, err := r.passes(ctx, slices.Concat(base, ma))
	if err != nil || ok {
		return ma, err
	}
	mb, err := r.minimize(ctx, b, slices.Concat(base, ma))
	return slices.Concat(ma, mb), err
}

func (r *reducer) passes(ctx context.Context, restore []string) (bool, error) {
	key := strings.Join(r.suite(restore), "\x00")
	if ok, seen := r.memo[key]; seen {
		return ok, nil
	}
	if r.runs >= r.budget {
		return false, errBudget
	}
	r.runs++
	res, err := r.execute(ctx, r.suite(restore))
	if err != nil {
		return false, err
	}
	ok := !res.Failed && !res.TimedOut
	r.memo[key] = ok
	return ok, nil
}

func (r *reducer) dependent(ctx context.Context, name string, providers []string, reason string, runAlone bool) report.OrderDependent {
	dep := report.OrderDependent{Package: r.p.pkg.ImportPath, Test: name, Providers: providers}
	alone := "not run alone"
	if runAlone {
		if res, err := r.execute(ctx, []string{name}); err == nil {
			dep.AloneFails = res.Failed || res.TimedOut
			alone = "passes alone"
			if dep.AloneFails {
				alone = "fails alone"
			}
		}
	}
	dep.Evidence = fmt.Sprintf("passes in the full suite, fails in the reduced suite without %s (%s); %s", strings.Join(providers, ", "), reason, alone)
	return dep
}
