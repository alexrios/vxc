package merge

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func formerSortBy[T any](items []T, key func(T) string) {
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

func formerSortAll(m *report.Mutation) {
	formerSortBy(m.Packages, func(p report.PackageResult) string { return p.Path })
	formerSortBy(m.Mutants, func(x report.Mutant) string {
		return fmt.Sprintf("%s\x00%s\x00%09d\x00%s\x00%s", x.Package, x.File, x.Line, x.Function, x.Key)
	})
	for i := range m.Mutants {
		m.Mutants[i].ID = i + 1
	}
	formerSortBy(m.DroppedAt, func(d report.DroppedSite) string { return fmt.Sprintf("%s\x00%09d\x00%s", d.File, d.Line, d.Operator) })
	formerSortBy(m.Tests, func(t report.TestResult) string { return t.Package + "\x00" + t.Name })
	formerSortBy(m.Candidates, func(c report.DeletionCandidate) string { return c.Package + "\x00" + c.Test })
}

func TestSortingKeepsTheOrderOfTheFormerKeysAndEncodings(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 9))
	words := []string{"", "a", "a\x00", "a\x01", "ab", "b", "é", "\xff", "a/b.go", "a.go", "Z"}
	lines := []int{-5, 0, 1, 9, 10, 999_999_999, 1_000_000_000, 12_345_678_901}
	word := func() string { return words[r.IntN(len(words))] }
	line := func() int { return lines[r.IntN(len(lines))] }
	for round := range 300 {
		n := r.IntN(60)
		build := func() (*report.Mutation, []report.Finding) {
			m := &report.Mutation{}
			var fs []report.Finding
			for i := range n {
				m.Packages = append(m.Packages, report.PackageResult{Path: word(), Builds: r.IntN(3)})
				m.Mutants = append(m.Mutants, report.Mutant{ID: i % 4, Package: word(), File: word(), Line: line(), Function: word(), Key: word(), RunMS: int64(r.IntN(3))})
				m.DroppedAt = append(m.DroppedAt, report.DroppedSite{File: word(), Line: line(), Operator: word(), Original: word()})
				m.Tests = append(m.Tests, report.TestResult{Package: word(), Name: word(), Kills: r.IntN(3)})
				m.Candidates = append(m.Candidates, report.DeletionCandidate{Package: word(), Test: word(), Kills: r.IntN(3)})
				fs = append(fs, report.Finding{File: word(), Line: line(), Column: line(), Rule: word(), Test: word(), Message: word(), Hint: word()})
			}
			return m, fs
		}
		got, findings := build()
		want := *got
		want.Packages, want.Mutants = append([]report.PackageResult(nil), got.Packages...), append([]report.Mutant(nil), got.Mutants...)
		want.DroppedAt, want.Tests = append([]report.DroppedSite(nil), got.DroppedAt...), append([]report.TestResult(nil), got.Tests...)
		want.Candidates = append([]report.DeletionCandidate(nil), got.Candidates...)
		wantFindings := append([]report.Finding(nil), findings...)
		sortAll(got)
		formerSortAll(&want)
		sortBy(findings, findingKey)
		formerSortBy(wantFindings, func(f report.Finding) string {
			return fmt.Sprintf("%s\x00%09d\x00%09d\x00%s\x00%s\x00%s", f.File, f.Line, f.Column, f.Rule, f.Test, f.Message)
		})
		if !reflect.DeepEqual(got, &want) || !reflect.DeepEqual(findings, wantFindings) {
			t.Fatalf("round %d: the orders differ", round)
		}
	}
}
