package policy

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func formerRemoveWaived(r *report.Report, active []Waiver) int {
	waived := 0
	covered := func(covers func(Waiver) bool) bool { return slices.ContainsFunc(active, covers) }
	kept := r.Findings[:0:0]
	for _, f := range r.Findings {
		if covered(func(w Waiver) bool { return w.coversFinding(&f, globMemo{}) }) {
			waived++
			continue
		}
		kept = append(kept, f)
	}
	r.Findings = kept
	if r.Mutation == nil {
		return waived
	}
	mutants := r.Mutation.Mutants[:0:0]
	for _, m := range r.Mutation.Mutants {
		if covered(func(w Waiver) bool { return w.coversMutant(&m, globMemo{}) }) {
			waived++
			continue
		}
		mutants = append(mutants, m)
	}
	r.Mutation.Mutants = mutants
	return waived
}

func TestRemoveWaivedKeepsWhatTheFormerFilterKept(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	pick := func(words ...string) string { return words[r.IntN(len(words))] }
	for round := range 2000 {
		var active []Waiver
		for range r.IntN(4) {
			active = append(active, Waiver{Rule: pick("", "", "VXA001"), Path: pick("", "*.go", "a/**", "**/x.go", "b/?.go"), Test: pick("", "", "TestA"), Line: r.IntN(2), Operator: pick("", "", "cond")})
		}
		got := &report.Report{}
		switch r.IntN(4) {
		case 0:
		case 1:
			got.Findings, got.Mutation = []report.Finding{}, &report.Mutation{Mutants: []report.Mutant{}}
		default:
			got.Mutation = &report.Mutation{}
			for i := range r.IntN(8) {
				got.Findings = append(got.Findings, report.Finding{Rule: pick("VXA001", "VXA002"), File: pick("a/x.go", "b/y.go", "x.go"), Test: pick("", "TestA"), Line: i})
				got.Mutation.Mutants = append(got.Mutation.Mutants, report.Mutant{ID: i, File: pick("a/x.go", "b/y.go", "./x.go"), Line: r.IntN(3), Operator: pick("cond", "arith")})
			}
		}
		want := *got
		if got.Mutation != nil {
			m := *got.Mutation
			want.Mutation = &m
		}
		before := fmt.Sprintf("%+v %+v", got.Findings, want.Mutation)
		a, b := removeWaived(got, active), formerRemoveWaived(&want, active)
		if a != b || !reflect.DeepEqual(got, &want) {
			t.Fatalf("round %d: %d waived, was %d\n got %+v\nwant %+v\nfrom %s", round, a, b, got, want, before)
		}
	}
}
