// Package merge combines the reports of parallel shards into one report.
package merge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	sortBy(out.Passes, func(b []byte, p *report.Pass) []byte { return append(b, p.Name...) })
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
	sortBy(m.Packages, func(b []byte, p *report.PackageResult) []byte { return append(b, p.Path...) })
	sortBy(m.Mutants, func(b []byte, x *report.Mutant) []byte {
		b = append(append(b, x.Package...), 0)
		b = append(append(b, x.File...), 0)
		b = append(appendPadded(b, x.Line), 0)
		b = append(append(b, x.Function...), 0)
		return append(b, x.Key...)
	})
	for i := range m.Mutants {
		m.Mutants[i].ID = i + 1
	}
	sortBy(m.DroppedAt, func(b []byte, d *report.DroppedSite) []byte {
		b = append(append(b, d.File...), 0)
		b = append(appendPadded(b, d.Line), 0)
		return append(b, d.Operator...)
	})
	sortBy(m.Tests, func(b []byte, t *report.TestResult) []byte {
		return append(append(append(b, t.Package...), 0), t.Name...)
	})
	sortBy(m.Candidates, func(b []byte, c *report.DeletionCandidate) []byte {
		return append(append(append(b, c.Package...), 0), c.Test...)
	})
}

func findingKey(b []byte, f *report.Finding) []byte {
	b = append(append(b, f.File...), 0)
	b = append(appendPadded(b, f.Line), 0)
	b = append(appendPadded(b, f.Column), 0)
	b = append(append(b, f.Rule...), 0)
	b = append(append(b, f.Test...), 0)
	return append(b, f.Message...)
}

func appendPadded(b []byte, n int) []byte {
	if n < 0 || n >= 1e9 {
		return fmt.Appendf(b, "%09d", n)
	}
	for unit := 100_000_000; unit > 0; unit /= 10 {
		b = append(b, byte('0'+n/unit%10))
	}
	return b
}

func sortBy[T any](items []T, appendKey func([]byte, *T) []byte) {
	var keys []byte
	ends := make([]int, len(items)+1)
	order := make([]int, len(items))
	for i := range items {
		keys = appendKey(keys, &items[i])
		ends[i+1], order[i] = len(keys), i
	}
	full := map[int]string{}
	encoded := func(i int) string {
		s, ok := full[i]
		if !ok {
			raw, _ := json.Marshal(items[i])
			s = string(raw)
			full[i] = s
		}
		return s
	}
	slices.SortFunc(order, func(i, j int) int {
		if c := bytes.Compare(keys[ends[i]:ends[i+1]], keys[ends[j]:ends[j+1]]); c != 0 || i == j {
			return c
		}
		if c := strings.Compare(encoded(i), encoded(j)); c != 0 {
			return c
		}
		return i - j
	})
	if slices.IsSorted(order) {
		return
	}
	sorted := make([]T, len(items))
	for i, from := range order {
		sorted[i] = items[from]
	}
	copy(items, sorted)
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
