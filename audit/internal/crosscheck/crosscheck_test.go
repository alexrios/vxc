package crosscheck

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func fixture() *report.Report {
	return &report.Report{
		Findings: []report.Finding{
			{Rule: "VXA001", Severity: report.Error, File: "money/money_test.go", Test: "TestLiar"},
			{Rule: "VXA001", Severity: report.Error, File: "money/money_test.go", Test: "TestHonest"},
			{Rule: "VXA005", Severity: report.Error, File: "money/money_test.go", Test: "TestEmptyKiller"},
			{Rule: "VXA003", Severity: report.Warning, File: "money/money_test.go", Test: "TestSlow"},
			{Rule: "VXA002", Severity: report.Error, File: "money/money_test.go", Test: "TestDup"},
			{Rule: "VXA004", Severity: report.Warning, File: "money/helpers_test.go"},
		},
		Mutation: &report.Mutation{
			Packages: []report.PackageResult{{Path: "example.com/corpus/money", Dir: "money"}},
			Tests: []report.TestResult{
				{Package: "example.com/corpus/money", Name: "TestLiar", Covers: 2, Kills: 1},
				{Package: "example.com/corpus/money", Name: "TestHonest", Covers: 1, Kills: 0},
				{Package: "example.com/corpus/money", Name: "TestEmptyKiller", Covers: 1, Kills: 3},
				{Package: "example.com/corpus/money", Name: "TestSlow", Covers: 1, Kills: 0},
				{Package: "example.com/corpus/money", Name: "TestWeak", Covers: 2, Kills: 0},
				{Package: "example.com/corpus/money", Name: "TestUncovering", Covers: 0, Kills: 0},
				{Package: "example.com/corpus/money", Name: "TestDup", Covers: 1, Kills: 1},
			},
			Candidates: []report.DeletionCandidate{{Package: "example.com/corpus/money", Test: "TestDup", Kills: 1}},
		},
	}
}

func TestCheck(t *testing.T) {
	res := Check(fixture())
	if res.StaticFP != 2 || res.StaticMiss != 1 {
		t.Errorf("FP=%d miss=%d, want 2 and 1: %v", res.StaticFP, res.StaticMiss, res.Contradictions)
	}
	joined := strings.Join(res.Contradictions, "\n")
	for _, want := range []string{
		"VXA001 flags example.com/corpus/money.TestLiar",
		"VXA005 flags example.com/corpus/money.TestEmptyKiller",
		"static miss: example.com/corpus/money.TestWeak",
		"TestDup is a deletion candidate",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}
	for _, unwanted := range []string{"TestHonest", "TestSlow", "TestUncovering"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("%s must not be contradicted:\n%s", unwanted, joined)
		}
	}
	if len(res.Contradictions) != 4 {
		t.Errorf("contradictions = %d, want 4", len(res.Contradictions))
	}
}

func TestCheckWithoutMutation(t *testing.T) {
	for _, r := range []*report.Report{nil, {Findings: fixture().Findings}} {
		res := Check(r)
		if res.StaticFP != 0 || res.StaticMiss != 0 || len(res.Contradictions) != 0 || res.Contradictions == nil {
			t.Errorf("result = %+v", res)
		}
	}
}

func TestCheckRootPackage(t *testing.T) {
	r := &report.Report{
		Findings: []report.Finding{{Rule: "VXA001", Severity: report.Error, File: "x_test.go", Test: "TestX"}},
		Mutation: &report.Mutation{
			Packages: []report.PackageResult{{Path: "example.com/x", Dir: "."}},
			Tests:    []report.TestResult{{Package: "example.com/x", Name: "TestX", Covers: 1, Kills: 2}},
		},
	}
	if res := Check(r); res.StaticFP != 1 {
		t.Errorf("root package FP = %d, want 1", res.StaticFP)
	}
}
