package merge

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func runShard(index, count int, digest string, pkg string, tests ...string) *report.Report {
	run := &report.TestRun{Mode: "selected", Packages: []report.TestPackage{{Path: pkg, WallMS: 10, Tests: []report.TestCase{}}}}
	for _, n := range tests {
		run.Packages[0].Tests = append(run.Packages[0].Tests, report.TestCase{Name: n, Status: "pass", Attempts: 1})
	}
	return &report.Report{Version: report.Version, Tool: "vxaudit", Run: run, Shard: &report.Shard{Index: index, Count: count, Digest: digest}}
}

func TestMergeJoinsAPackageSplitAcrossShards(t *testing.T) {
	got, err := Merge(runShard(2, 2, "d", "m/a", "TestB"), runShard(1, 2, "d", "m/a", "TestA"))
	if err != nil {
		t.Fatal(err)
	}
	pkgs := got.Run.Packages
	if len(pkgs) != 1 || len(pkgs[0].Tests) != 2 || pkgs[0].Tests[0].Name != "TestA" || pkgs[0].Tests[1].Name != "TestB" {
		t.Fatalf("merged packages %+v", pkgs)
	}
}

func TestMergeRefusesShardSetsThatCannotEqualTheFullRun(t *testing.T) {
	cases := map[string][]*report.Report{
		"a shard is missing":         {runShard(1, 3, "d", "m/a"), runShard(3, 3, "d", "m/b")},
		"a shard is given twice":     {runShard(1, 2, "d", "m/a"), runShard(1, 2, "d", "m/b")},
		"digests differ":             {runShard(1, 2, "x", "m/a"), runShard(2, 2, "y", "m/b")},
		"a plain report is mixed in": {runShard(1, 2, "d", "m/a"), {Version: report.Version, Tool: "vxaudit"}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Merge(in...); err == nil || !strings.Contains(err.Error(), "merge:") {
				t.Fatalf("err = %v, want a merge refusal", err)
			}
		})
	}
}

func TestMergeDropsDuplicateFindingsOfAPackageSplitAcrossShards(t *testing.T) {
	a, b := runShard(1, 2, "d", "m/a"), runShard(2, 2, "d", "m/a")
	f := report.Finding{Rule: "VXA405", File: "a", Line: 1, Message: "vet"}
	a.Findings, b.Findings = []report.Finding{f}, []report.Finding{f}
	got, err := Merge(a, b)
	if err != nil || len(got.Findings) != 1 {
		t.Fatalf("findings %d, err %v, want one", len(got.Findings), err)
	}
}

func TestMergeBlocksMutationWhenAnyShardHasAFailingTest(t *testing.T) {
	failing := runShard(1, 2, "d", "m/a", "TestA")
	failing.Run.Packages[0].Failed = true
	failing.Run.Packages[0].Tests[0].Status = "fail"
	failing.MutationBlocked = report.MutationBlockedByTests
	mutating := runShard(2, 2, "d", "m/b", "TestB")
	mutating.Mutation = &report.Mutation{Operator: "all", Mutants: []report.Mutant{{Key: "k", Status: report.Killed}}}
	for _, in := range [][]*report.Report{{failing, mutating}, {mutating, failing}} {
		got, err := Merge(in...)
		if err != nil {
			t.Fatal(err)
		}
		if got.Mutation != nil || got.MutationBlocked != report.MutationBlockedByTests {
			t.Fatalf("mutation %v blocked %q, want none and %q", got.Mutation, got.MutationBlocked, report.MutationBlockedByTests)
		}
	}
}

func TestMergeKeepsMutationWhenEveryShardPassed(t *testing.T) {
	a, b := runShard(1, 2, "d", "m/a", "TestA"), runShard(2, 2, "d", "m/b", "TestB")
	b.Mutation = &report.Mutation{Operator: "all", Mutants: []report.Mutant{{Key: "k", Status: report.Killed}}}
	got, err := Merge(a, b)
	if err != nil || got.Mutation == nil || got.MutationBlocked != "" {
		t.Fatalf("mutation %v blocked %q err %v, want the mutation kept", got.Mutation, got.MutationBlocked, err)
	}
}
