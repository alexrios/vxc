// Package gen writes tests that kill surviving mutants and accepts a test only with proof: it compiles, passes on the original,
// fails on the mutant and is stable. Tier 1 finds distinguishing inputs for simple pure functions; Verify judges any candidate test.
package gen

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const maxCases = 8

// Options configure one generation run.
type Options struct {
	Root   string
	DryRun bool
	Tags   string
	Log    io.Writer
}

// Change is one test file written or extended.
type Change struct {
	Rel  string
	Path string
	Old  []byte
	New  []byte
}

// Refusal is a candidate test that failed verification, with the reason.
type Refusal struct {
	Mutant   int    `json:"mutant"`
	Function string `json:"function"`
	Reason   string `json:"reason"`
}

// Result is what a run did: the test files, the mutants killed, the refusals and the score before and after.
type Result struct {
	SurvivedBefore int
	SurvivedAfter  int
	Killed         int
	NotEligible    int
	NoInput        int
	ScoreBefore    float64
	ScoreAfter     float64
	Changes        []Change
	Refused        []Refusal
	Notes          []string
}

type pkgJob struct {
	pkg     golist.Package
	root    string
	opts    Options
	rep     *report.Report
	typed   *engine.Typed
	srcs    map[string][]byte
	pending map[string][]byte
	old     map[string][]byte
	res     *Result
}

// Run generates verified tests for every surviving mutant of rep it can and marks the killed ones in rep.
// Unless DryRun is set, the accepted test files are written under the package directories.
func Run(ctx context.Context, rep *report.Report, opts Options) (*Result, error) {
	if rep.Mutation == nil {
		return nil, errors.New("report has no mutation result")
	}
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	root := opts.Root
	if root == "" {
		root = rep.Root
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("root: %w", err)
	}
	res := &Result{ScoreBefore: score(rep)}
	byPkg := map[string][]int{}
	var order []string
	for i, m := range rep.Mutation.Mutants {
		if m.Status != report.Survived {
			continue
		}
		res.SurvivedBefore++
		if _, ok := byPkg[m.Package]; !ok {
			order = append(order, m.Package)
		}
		byPkg[m.Package] = append(byPkg[m.Package], i)
	}
	if len(order) == 0 {
		res.ScoreAfter = res.ScoreBefore
		return res, nil
	}
	pkgs, err := golist.LoadTags(ctx, root, opts.Tags, order)
	if err != nil {
		return nil, err
	}
	index := map[string]golist.Package{}
	for _, p := range pkgs {
		index[p.ImportPath] = p
	}
	for _, path := range order {
		pkg, ok := index[path]
		if !ok {
			res.Notes = append(res.Notes, path+": package not found")
			continue
		}
		job := &pkgJob{pkg: pkg, root: root, opts: opts, rep: rep, res: res, pending: map[string][]byte{}, old: map[string][]byte{}}
		if err := job.run(ctx, byPkg[path]); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			res.Notes = append(res.Notes, path+": "+err.Error())
		}
		if err := job.flush(); err != nil {
			return nil, err
		}
	}
	res.SurvivedAfter = res.SurvivedBefore - res.Killed
	res.ScoreAfter = score(rep)
	return res, nil
}

func score(rep *report.Report) float64 {
	var killed, survived int
	for _, m := range rep.Mutation.Mutants {
		switch m.Status {
		case report.Killed:
			killed++
		case report.Survived:
			survived++
		}
	}
	if killed+survived == 0 {
		return 0
	}
	return float64(killed) / float64(killed+survived)
}

func (j *pkgJob) flush() error {
	var paths []string
	for p := range j.pending {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		rel, err := filepath.Rel(j.root, p)
		if err != nil {
			rel = p
		}
		j.res.Changes = append(j.res.Changes, Change{Rel: filepath.ToSlash(rel), Path: p, Old: j.old[p], New: j.pending[p]})
		if j.opts.DryRun {
			continue
		}
		if err := engine.WriteFile(p, j.pending[p]); err != nil {
			return err
		}
	}
	return nil
}

type fnGroup struct {
	file    string
	plan    *fnPlan
	mutants []int
}

func (j *pkgJob) run(ctx context.Context, idx []int) error {
	if err := j.load(); err != nil {
		return err
	}
	groups := j.groups(idx)
	if len(groups) == 0 {
		return nil
	}
	tmp, err := os.MkdirTemp("", "vxaudit-gen-")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	calls := probeCalls(groups)
	var targets []Target
	for _, g := range groups {
		for _, i := range g.mutants {
			targets = append(targets, j.target(i))
		}
	}
	binary, err := schemata{pkg: j.pkg, tmp: tmp, tags: j.opts.Tags, targets: targets,
		extra: map[string][]byte{probeFileName: probeSource(j.pkg.Name, calls)}}.build(ctx)
	if err != nil {
		return fmt.Errorf("probe build: %w", err)
	}
	orig, err := j.stableRows(ctx, binary, tmp)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if err := j.generate(ctx, binary, tmp, g, calls, orig); err != nil {
			return err
		}
	}
	return nil
}

func (j *pkgJob) load() error {
	j.srcs = map[string][]byte{}
	for _, name := range j.pkg.GoFiles {
		src, err := os.ReadFile(filepath.Join(j.pkg.Dir, name))
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		j.srcs[name] = src
	}
	var err error
	j.typed, err = engine.TypeCheck(j.pkg.Name, j.srcs)
	return err
}

func (j *pkgJob) target(i int) Target {
	m := j.rep.Mutation.Mutants[i]
	return Target{ID: m.ID, Function: m.Function, File: filepath.Base(m.File), Line: m.Line, Operator: m.Operator, Original: m.Original}
}

func (j *pkgJob) groups(idx []int) []fnGroup {
	index := map[string]int{}
	var groups []fnGroup
	for _, i := range idx {
		m := j.rep.Mutation.Mutants[i]
		key := filepath.Base(m.File) + "\x00" + m.Function
		k, ok := index[key]
		if !ok {
			k = len(groups)
			index[key] = k
			groups = append(groups, fnGroup{file: filepath.Base(m.File)})
		}
		groups[k].mutants = append(groups[k].mutants, i)
	}
	var kept []fnGroup
	for _, g := range groups {
		file := j.typed.Files[g.file]
		var fn *ast.FuncDecl
		if file != nil {
			fn = engine.FindFunc(j.typed.Fset, file, j.rep.Mutation.Mutants[g.mutants[0]].Function)
		}
		var plan *fnPlan
		if fn != nil {
			plan, _ = analyze(j.typed, fn)
		}
		if plan == nil {
			j.res.NotEligible += len(g.mutants)
			continue
		}
		g.plan = plan
		kept = append(kept, g)
	}
	return kept
}

func probeCalls(groups []fnGroup) []probeCall {
	var calls []probeCall
	for _, g := range groups {
		for _, args := range g.plan.cands {
			calls = append(calls, probeCall{plan: g.plan, args: args})
		}
	}
	return calls
}

func (j *pkgJob) stableRows(ctx context.Context, binary, tmp string) (map[int]row, error) {
	first, err := runProbe(ctx, binary, j.pkg.Dir, tmp, "orig-1", 0, "")
	if err != nil {
		return nil, err
	}
	second, err := runProbe(ctx, binary, j.pkg.Dir, tmp, "orig-2", 0, "")
	if err != nil {
		return nil, err
	}
	stable := map[int]row{}
	for g, r := range first {
		if o, ok := second[g]; ok && r.usable() && r.same(o) {
			stable[g] = r
		}
	}
	return stable, nil
}

func (j *pkgJob) generate(ctx context.Context, binary, tmp string, g fnGroup, calls []probeCall, orig map[int]row) error {
	diffs := map[int]map[int]bool{}
	for _, i := range g.mutants {
		m := j.rep.Mutation.Mutants[i]
		rows, err := runProbe(ctx, binary, j.pkg.Dir, tmp, fmt.Sprintf("m%d", m.ID), m.ID, g.plan.key)
		if err != nil {
			return err
		}
		set := map[int]bool{}
		for n, c := range calls {
			o, usable := orig[n]
			if r, seen := rows[n]; c.plan == g.plan && usable && seen && !r.same(o) {
				set[n] = true
			}
		}
		if len(set) == 0 {
			j.res.NoInput++
			continue
		}
		diffs[i] = set
	}
	chosen := cover(diffs)
	if len(chosen) == 0 {
		return nil
	}
	cases := make([]testCase, len(chosen))
	for k, n := range chosen {
		cases[k] = testCase{args: calls[n].args, want: orig[n].Out}
	}
	return j.verifyGroup(ctx, g, diffs, cases)
}

func cover(diffs map[int]map[int]bool) []int {
	left := map[int]bool{}
	for i := range diffs {
		left[i] = true
	}
	var chosen []int
	for len(left) > 0 && len(chosen) < maxCases {
		counts := map[int]int{}
		for i := range left {
			for n := range diffs[i] {
				counts[n]++
			}
		}
		best, bestCount := -1, 0
		for n, c := range counts {
			if c > bestCount || c == bestCount && n < best {
				best, bestCount = n, c
			}
		}
		if best < 0 {
			break
		}
		chosen = append(chosen, best)
		for i := range left {
			if diffs[i][best] {
				delete(left, i)
			}
		}
	}
	return chosen
}

func (j *pkgJob) testPath(file string) string {
	return filepath.Join(j.pkg.Dir, strings.TrimSuffix(file, ".go")+"_vxaudit_test.go")
}

func (j *pkgJob) verifyGroup(ctx context.Context, g fnGroup, diffs map[int]map[int]bool, cases []testCase) error {
	path := j.testPath(g.file)
	current, known := j.pending[path]
	if !known {
		current, _ = os.ReadFile(path)
	}
	var content []byte
	var err error
	if len(current) == 0 {
		content, err = newTestFile(j.pkg.Name, g.plan, cases)
	} else {
		content, err = extendTestFile(current, j.pkg.Name, g.plan, cases)
	}
	if err != nil {
		return err
	}
	var targets []Target
	for _, i := range sortedKeys(diffs) {
		targets = append(targets, j.target(i))
	}
	verdicts, err := Verify(ctx, j.pkg, j.opts.Tags, Candidate{Name: filepath.Base(path), Content: content}, targets)
	if err != nil {
		return err
	}
	accepted := false
	for _, i := range sortedKeys(diffs) {
		m := &j.rep.Mutation.Mutants[i]
		v := verdicts[m.ID]
		if !v.Accepted {
			j.res.Refused = append(j.res.Refused, Refusal{Mutant: m.ID, Function: m.Function, Reason: v.Reason})
			continue
		}
		accepted = true
		j.markKilled(m, path, g.plan.testName)
	}
	if accepted {
		if _, ok := j.old[path]; !ok {
			j.old[path] = current
		}
		j.pending[path] = content
	}
	return nil
}

func (j *pkgJob) markKilled(m *report.Mutant, path, testName string) {
	rel, err := filepath.Rel(j.root, path)
	if err != nil {
		rel = path
	}
	m.Status = report.Killed
	m.KilledBy = []string{testName}
	m.GeneratedTest = filepath.ToSlash(rel) + ":" + testName
	j.rep.Mutation.KilledByGenerated++
	j.rep.Summary.Killed++
	j.rep.Summary.Survived--
	j.rep.Summary.PseudoTested--
	if total := j.rep.Summary.Killed + j.rep.Summary.Survived; total > 0 {
		j.rep.Summary.MutationScore = float64(j.rep.Summary.Killed) / float64(total)
	}
	for k := range j.rep.Mutation.Packages {
		if p := &j.rep.Mutation.Packages[k]; p.Path == m.Package {
			p.Killed++
			p.Survived--
		}
	}
	j.res.Killed++
}

func sortedKeys(m map[int]map[int]bool) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
