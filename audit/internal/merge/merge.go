// Package merge combines the reports of parallel shards into one report.
package merge

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// Merge combines shard reports into one, independent of argument order; the Summary is left zero, so call Summarize on the result.
// Shards of one CI pass must share their plan digest and cover 1..N exactly once, or it errors.
func Merge(reports ...*report.Report) (*report.Report, error) {
	if len(reports) == 0 {
		return nil, errors.New("merge: no reports")
	}
	for i, r := range reports {
		if r == nil {
			return nil, fmt.Errorf("merge: report %d is nil", i)
		}
	}
	if err := checkCompatible(reports); err != nil {
		return nil, err
	}
	if err := checkShards(reports); err != nil {
		return nil, err
	}
	out := &report.Report{Version: reports[0].Version, Tool: reports[0].Tool, Root: reports[0].Root}
	var patterns []string
	for _, r := range reports {
		patterns = append(patterns, r.Patterns...)
		out.Passes = append(out.Passes, r.Passes...)
		out.Findings = append(out.Findings, r.Findings...)
		out.Partial = out.Partial || r.Partial
	}
	out.Patterns = uniqueSorted(patterns)
	sortBy(out.Passes, func(p report.Pass) string { return p.Name })
	sortBy(out.Findings, findingKey)
	if reports[0].Shard != nil {
		out.Findings = dedupeFindings(out.Findings)
	}
	out.Run = mergeRun(reports)
	out.Mutation = mergeMutation(reports)
	if reason := mutationBlocked(reports, out.Run); reason != "" {
		out.Mutation, out.MutationBlocked = nil, reason
	}
	return out, nil
}

func checkCompatible(reports []*report.Report) error {
	operator := ""
	for _, r := range reports {
		if r.Version != reports[0].Version {
			return fmt.Errorf("merge: versions differ: %d and %d", reports[0].Version, r.Version)
		}
		if r.Mutation == nil {
			continue
		}
		if operator != "" && r.Mutation.Operator != operator {
			return fmt.Errorf("merge: operators differ: %q and %q", operator, r.Mutation.Operator)
		}
		operator = r.Mutation.Operator
	}
	return nil
}

func mergeMutation(reports []*report.Report) *report.Mutation {
	var out *report.Mutation
	var selections, sinces []string
	for _, r := range reports {
		m := r.Mutation
		if m == nil {
			continue
		}
		if out == nil {
			out = &report.Mutation{Operator: m.Operator}
		}
		out.Matrix = out.Matrix || m.Matrix
		out.Budget = mergeBudget(out.Budget, m.Budget)
		out.CacheHits += m.CacheHits
		out.Dropped += m.Dropped
		out.DroppedAt = append(out.DroppedAt, m.DroppedAt...)
		out.Packages = append(out.Packages, m.Packages...)
		out.Mutants = append(out.Mutants, m.Mutants...)
		out.Tests = append(out.Tests, m.Tests...)
		out.Candidates = append(out.Candidates, m.Candidates...)
		selections = append(selections, m.Selection)
		sinces = append(sinces, m.Since)
	}
	if out == nil {
		return nil
	}
	out.Selection = strings.Join(uniqueSorted(selections), ",")
	out.Since = strings.Join(uniqueSorted(sinces), ",")
	sortAll(out)
	return out
}

func sortAll(m *report.Mutation) {
	sortBy(m.Packages, func(p report.PackageResult) string { return p.Path })
	sortBy(m.Mutants, func(x report.Mutant) string {
		return fmt.Sprintf("%s\x00%s\x00%09d\x00%s\x00%s", x.Package, x.File, x.Line, x.Function, x.Key)
	})
	for i := range m.Mutants {
		m.Mutants[i].ID = i + 1
	}
	sortBy(m.DroppedAt, func(d report.DroppedSite) string { return fmt.Sprintf("%s\x00%09d\x00%s", d.File, d.Line, d.Operator) })
	sortBy(m.Tests, func(t report.TestResult) string { return t.Package + "\x00" + t.Name })
	sortBy(m.Candidates, func(c report.DeletionCandidate) string { return c.Package + "\x00" + c.Test })
}

func findingKey(f report.Finding) string {
	return fmt.Sprintf("%s\x00%09d\x00%09d\x00%s\x00%s\x00%s", f.File, f.Line, f.Column, f.Rule, f.Test, f.Message)
}

func sortBy[T any](items []T, key func(T) string) {
	type keyed struct {
		primary, full string
		item          T
	}
	rows := make([]keyed, len(items))
	for i, it := range items {
		raw, _ := json.Marshal(it)
		rows[i] = keyed{primary: key(it), full: string(raw), item: it}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].primary != rows[j].primary {
			return rows[i].primary < rows[j].primary
		}
		return rows[i].full < rows[j].full
	})
	for i := range rows {
		items[i] = rows[i].item
	}
}

func uniqueSorted(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		if s != "" {
			set[s] = true
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func mergeBudget(a, b *report.BudgetStats) *report.BudgetStats {
	if b == nil {
		return a
	}
	if a == nil {
		c := *b
		return &c
	}
	a.BudgetMS = max(a.BudgetMS, b.BudgetMS)
	a.Planned += b.Planned
	a.Run += b.Run
	a.Skipped += b.Skipped
	a.Partial = a.Partial || b.Partial
	return a
}
