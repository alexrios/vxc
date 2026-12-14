package merge

import (
	"reflect"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func shardReport(tag string, line int) *report.Report {
	return &report.Report{
		Version:  report.Version,
		Tool:     "vxaudit",
		Root:     "/r",
		Patterns: []string{"./...", tag},
		Passes:   []report.Pass{{Name: "mutate-" + tag, WallMS: 5}},
		Findings: []report.Finding{{Rule: "VXA101", File: tag + ".go", Line: line, Message: tag}},
		Mutation: &report.Mutation{
			Operator:   "zero-return",
			Selection:  "all",
			CacheHits:  line,
			Dropped:    1,
			DroppedAt:  []report.DroppedSite{{File: tag + ".go", Line: line, Operator: "arith"}},
			Packages:   []report.PackageResult{{Path: "m/" + tag}},
			Mutants:    []report.Mutant{{ID: 1, Key: "k-" + tag, Package: "m/" + tag, File: tag + ".go", Line: line}},
			Tests:      []report.TestResult{{Package: "m/" + tag, Name: "TestA"}},
			Candidates: []report.DeletionCandidate{{Package: "m/" + tag, Test: "TestB"}},
		},
	}
}

func TestMergeCombinesAndSums(t *testing.T) {
	got, err := Merge(shardReport("b", 2), shardReport("a", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got.Mutation.CacheHits != 3 || len(got.Mutation.Mutants) != 2 || len(got.Findings) != 2 {
		t.Fatalf("unexpected merge: %+v", got.Mutation)
	}
	if got.Mutation.Dropped != 2 || len(got.Mutation.DroppedAt) != 2 || got.Mutation.DroppedAt[0].File != "a.go" {
		t.Fatalf("dropped sites not summed and sorted: %+v", got.Mutation.DroppedAt)
	}
	if got.Mutation.Mutants[0].Package != "m/a" || got.Mutation.Mutants[0].ID != 1 || got.Mutation.Mutants[1].ID != 2 {
		t.Fatalf("mutants not sorted and renumbered: %+v", got.Mutation.Mutants)
	}
	if !reflect.DeepEqual(got.Patterns, []string{"./...", "a", "b"}) {
		t.Fatalf("patterns = %v", got.Patterns)
	}
	if got.Summary != (report.Summary{}) {
		t.Fatalf("summary must stay zero: %+v", got.Summary)
	}
}

func TestMergeOrderIndependent(t *testing.T) {
	reports := []*report.Report{shardReport("a", 1), shardReport("b", 2), shardReport("c", 3)}
	orders := [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}, {1, 0, 2}}
	var first *report.Report
	for _, o := range orders {
		got, err := Merge(reports[o[0]], reports[o[1]], reports[o[2]])
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = got
		} else if !reflect.DeepEqual(first, got) {
			t.Fatalf("order %v changed the result", o)
		}
	}
}

func TestMergeRejectsMismatch(t *testing.T) {
	a, b := shardReport("a", 1), shardReport("b", 2)
	b.Version = report.Version + 1
	if _, err := Merge(a, b); err == nil {
		t.Fatal("versions differ but merged")
	}
	c := shardReport("c", 3)
	c.Mutation.Operator = "other"
	if _, err := Merge(shardReport("a", 1), c); err == nil {
		t.Fatal("operators differ but merged")
	}
	if _, err := Merge(); err == nil {
		t.Fatal("empty merge accepted")
	}
	if _, err := Merge(a, nil); err == nil {
		t.Fatal("nil report accepted")
	}
}

func TestMergeWithoutMutation(t *testing.T) {
	a, b := shardReport("a", 1), shardReport("b", 2)
	a.Mutation, b.Mutation = nil, nil
	got, err := Merge(a, b)
	if err != nil || got.Mutation != nil || len(got.Findings) != 2 {
		t.Fatalf("got %+v err %v", got, err)
	}
}
