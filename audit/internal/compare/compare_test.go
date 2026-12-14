package compare

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func finding(rule, file, test string, line int) report.Finding {
	return report.Finding{Rule: rule, Name: rule, Severity: report.Warning, File: file, Line: line, Test: test}
}

func TestCompareMatchesFindingsByRuleFileAndTestNotLine(t *testing.T) {
	before := &report.Report{Root: "/old/tree", Findings: []report.Finding{
		finding("VXA001", "/old/tree/pkg/a_test.go", "TestA", 10),
		finding("VXA002", "/old/tree/pkg/b_test.go", "TestB", 5),
		finding("VXA002", "/old/tree/pkg/b_test.go", "TestB", 9),
	}}
	after := &report.Report{Root: "/new/tree", Findings: []report.Finding{
		finding("VXA001", "/new/tree/pkg/a_test.go", "TestA", 42),
		finding("VXA003", "/new/tree/pkg/c_test.go", "TestC", 1),
	}}
	res := Compare(before, after)
	want := []RuleDelta{
		{Rule: "VXA001", Fixed: 0, New: 0, Unchanged: 1},
		{Rule: "VXA002", Fixed: 2, New: 0, Unchanged: 0},
		{Rule: "VXA003", Fixed: 0, New: 1, Unchanged: 0},
	}
	if !slices.Equal(res.Rules, want) {
		t.Fatalf("rules = %+v, want %+v", res.Rules, want)
	}
	if res.FixedFindings != 2 || res.NewFindings != 1 || res.UnchangedFindings != 1 {
		t.Fatalf("totals fixed=%d new=%d unchanged=%d", res.FixedFindings, res.NewFindings, res.UnchangedFindings)
	}
	if !res.Worse() {
		t.Fatal("a new finding must make the result worse")
	}
}

func TestCompareCountsDuplicatesAsCounts(t *testing.T) {
	before := &report.Report{Findings: []report.Finding{finding("VXA001", "a_test.go", "TestA", 1), finding("VXA001", "a_test.go", "TestA", 2)}}
	after := &report.Report{Findings: []report.Finding{finding("VXA001", "a_test.go", "TestA", 1)}}
	res := Compare(before, after)
	if res.FixedFindings != 1 || res.UnchangedFindings != 1 || res.NewFindings != 0 {
		t.Fatalf("fixed=%d unchanged=%d new=%d", res.FixedFindings, res.UnchangedFindings, res.NewFindings)
	}
	if res.Worse() {
		t.Fatal("removing a duplicate must not be worse")
	}
}

func TestCompareWallUsesPruneWhenBothSidesHaveIt(t *testing.T) {
	before := &report.Report{Mutation: &report.Mutation{
		Tests: []report.TestResult{{WallMS: 900}},
		Prune: &report.Prune{WallBeforeMS: 1000, WallAfterMS: 400},
	}}
	after := &report.Report{Mutation: &report.Mutation{
		Tests: []report.TestResult{{WallMS: 300}},
		Prune: &report.Prune{WallBeforeMS: 1000, WallAfterMS: 400},
	}}
	res := Compare(before, after)
	if res.WallSource != "prune" || res.WallBeforeMS != 1000 || res.WallAfterMS != 400 {
		t.Fatalf("wall = %s %d -> %d", res.WallSource, res.WallBeforeMS, res.WallAfterMS)
	}
}

func TestCompareWallFallsBackToTestsWhenPruneMissing(t *testing.T) {
	before := &report.Report{Mutation: &report.Mutation{Tests: []report.TestResult{{WallMS: 700}, {WallMS: 300}}}}
	after := &report.Report{Mutation: &report.Mutation{Tests: []report.TestResult{{WallMS: 400}}}}
	res := Compare(before, after)
	if res.WallSource != "tests" || res.WallBeforeMS != 1000 || res.WallAfterMS != 400 {
		t.Fatalf("wall = %s %d -> %d", res.WallSource, res.WallBeforeMS, res.WallAfterMS)
	}
}

func TestCompareNilMutationIsNotScoredAndNotWorse(t *testing.T) {
	before := &report.Report{Summary: report.Summary{MutationScore: 0.9}}
	after := &report.Report{Summary: report.Summary{MutationScore: 0.1}, Mutation: &report.Mutation{}}
	res := Compare(before, after)
	if res.HasMutation || res.Worse() {
		t.Fatalf("HasMutation=%v Worse=%v, want false false", res.HasMutation, res.Worse())
	}
	if res.WallSource != "tests" {
		t.Fatalf("WallSource = %q", res.WallSource)
	}
}

func TestWorseOnLowerScoreOnly(t *testing.T) {
	before := &report.Report{Mutation: &report.Mutation{}, Summary: report.Summary{MutationScore: 0.9}}
	after := &report.Report{Mutation: &report.Mutation{}, Summary: report.Summary{MutationScore: 0.8}}
	if !Compare(before, after).Worse() {
		t.Fatal("lower score must be worse")
	}
	after.Summary.MutationScore = 0.9
	if Compare(before, after).Worse() {
		t.Fatal("equal score with no new findings must not be worse")
	}
}

func TestWriteFormats(t *testing.T) {
	before := &report.Report{Findings: []report.Finding{finding("VXA001", "a_test.go", "TestA", 1)}, Summary: report.Summary{CostPerRunUSD: 0.5}}
	after := &report.Report{Summary: report.Summary{CostPerRunUSD: 0.25}}
	res := Compare(before, after)
	for _, format := range []string{"pretty", "md", "ai", "json"} {
		var buf bytes.Buffer
		if err := Write(&buf, format, res); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !strings.Contains(buf.String(), "VXA001") {
			t.Fatalf("%s output lacks the rule row: %s", format, buf.String())
		}
	}
	var buf bytes.Buffer
	if err := Write(&buf, "json", res); err != nil {
		t.Fatal(err)
	}
	var decoded Result
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("json does not decode: %v", err)
	}
	if decoded.FixedFindings != 1 {
		t.Fatalf("decoded fixed = %d", decoded.FixedFindings)
	}
}
