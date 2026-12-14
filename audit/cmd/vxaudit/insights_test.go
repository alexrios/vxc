package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/insights"
	"github.com/versatile-sh/vxc/audit/report"
)

func writeFixtureReport(t *testing.T, dir string, rep report.Report) string {
	t.Helper()
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fixtureReport() report.Report {
	return report.Report{
		Summary: report.Summary{WallMS: 300},
		Mutation: &report.Mutation{
			Tests: []report.TestResult{{Package: "ex/p", Name: "TestA", WallMS: 100, Kills: 2, UniqueKills: 1}},
		},
	}
}

func TestInsightsRecordThenAnalyze(t *testing.T) {
	dir := t.TempDir()
	rep := writeFixtureReport(t, dir, fixtureReport())
	store := filepath.Join(dir, "history.jsonl")
	var out, errOut bytes.Buffer
	if code := runInsights([]string{"-record", rep, "-store", store}, &out, &errOut); code != 0 {
		t.Fatalf("record exit %d: %s", code, errOut.String())
	}
	if code := runInsights([]string{"-store", store, "-format", "json"}, &out, &errOut); code != 0 {
		t.Fatalf("analyze exit %d: %s", code, errOut.String())
	}
	var got struct {
		Health insights.Health `json:"health"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("analyze json: %v\n%s", err, out.String())
	}
	if got.Health.Runs != 1 || len(got.Health.Slowest) != 1 || got.Health.Slowest[0].Name != "TestA" {
		t.Fatalf("health = %+v", got.Health)
	}
}

func TestInsightsRejectsUnknownFormat(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runInsights([]string{"-format", "yaml"}, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestInsightsMissingReportFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runInsights([]string{"-record", filepath.Join(t.TempDir(), "none.json")}, &out, &errOut); code == 0 {
		t.Fatal("want failure for a missing report")
	}
}
