package compat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func strictDecode(t *testing.T, raw []byte, into any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("output does not match the documented schema: %v\n%s", err, raw)
	}
}

func TestGorgonJSONFollowsTheDocumentedSchema(t *testing.T) {
	run := goldenRun(t)
	g := Gorgon{}
	g.prepare(run)
	raw, err := GorgonJSON(run)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Summary struct {
			Killed        int     `json:"killed"`
			Survived      int     `json:"survived"`
			Untested      int     `json:"untested"`
			Timeout       int     `json:"timeout"`
			CompileErrors int     `json:"compile_errors"`
			RuntimeErrors int     `json:"runtime_errors"`
			TotalErrors   int     `json:"total_errors"`
			Invalid       int     `json:"invalid"`
			Total         int     `json:"total"`
			Score         float64 `json:"score"`
		} `json:"summary"`
		Mutants []struct {
			ID       int    `json:"id"`
			Status   string `json:"status"`
			Operator string `json:"operator"`
			File     string `json:"file"`
			Line     int    `json:"line"`
			Column   int    `json:"column"`
			KilledBy string `json:"killed_by"`
			Error    string `json:"error"`
		} `json:"mutants"`
	}
	strictDecode(t, raw, &doc)
	if doc.Summary.Total != 7 || doc.Summary.Killed != 2 || doc.Summary.Survived != 4 || doc.Summary.Untested != 1 {
		t.Fatalf("summary = %+v", doc.Summary)
	}
	if want := float64(2) / float64(7) * 100; doc.Summary.Score != want {
		t.Fatalf("score = %v, want killed/(killed+survived+untested+timeout) = %v", doc.Summary.Score, want)
	}
	if !strings.HasPrefix(string(raw), "{\n  \"summary\": {\n    \"killed\"") {
		t.Fatalf("json is not indented by two spaces in the peer's key order:\n%s", raw)
	}
	for _, m := range doc.Mutants {
		if m.Operator == "" || m.File == "" || m.ID == 0 {
			t.Fatalf("mutant %+v lacks a field the peer always writes", m)
		}
	}
}

func TestGorgonTextAndThresholdExit(t *testing.T) {
	run := goldenRun(t)
	var stdout, stderr bytes.Buffer
	code := Gorgon{Threshold: 80, ShowSurvived: true}.WriteGorgon(&stdout, &stderr, run)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 below the threshold", code)
	}
	lines := strings.Split(stdout.String(), "\n")
	if !regexp.MustCompile(`^Mutation Score +Killed +Survived +Compile Errors +Runtime Errors +Timeout +Untested +Invalid +Total$`).MatchString(lines[0]) {
		t.Fatalf("header = %q", lines[0])
	}
	if !regexp.MustCompile(`^28\.57% +2 +4 +0 +0 +0 +1 +0 +7$`).MatchString(lines[1]) {
		t.Fatalf("row = %q", lines[1])
	}
	if !strings.Contains(stdout.String(), "\nSurvived Mutants:\n- survived in calc.go:4:10 (Operator: boundary_value)\n") {
		t.Fatalf("survivor lines:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "vxaudit: note: 2 killed, 4 survived, 1 untested, 0 timeout; 0 compile errors and 0 invalid are left out of the score") || !strings.Contains(stderr.String(), "-update-baseline") {
		t.Fatalf("calibration note missing: %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "mutation score 28.57% is below threshold 80.00%") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestGorgonJUnitFollowsTheDocumentedSchema(t *testing.T) {
	run := goldenRun(t)
	Gorgon{}.prepare(run)
	raw, err := GorgonJUnit(run)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{`<?xml version="1.0" encoding="UTF-8"?>`, `<testsuite name="Mutation Testing" killed="2" survived="4"`, `<failure message="Mutant survived">`, `<skipped message="Package failed to compile or has no tests">`} {
		if !strings.Contains(s, want) {
			t.Errorf("junit lacks %q:\n%s", want, s)
		}
	}
}

func TestMutestingReportFollowsTheDocumentedSchema(t *testing.T) {
	run := goldenRun(t)
	for i := range run.Mutants {
		if run.Mutants[i].Operator == "cond" {
			run.Mutants[i].Operator = "arith"
		}
	}
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	code := Mutesting{}.WriteMutesting(&stdout, &stderr, run)
	if code != 0 {
		t.Fatalf("exit = %d: go-mutesting exits 0 after a finished run", code)
	}
	raw, err := os.ReadFile(filepath.Join("report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Stats struct {
			TotalMutantsCount    int64   `json:"totalMutantsCount"`
			KilledCount          int64   `json:"killedCount"`
			NotCoveredCount      int64   `json:"notCoveredCount"`
			EscapedCount         int64   `json:"escapedCount"`
			ErrorCount           int64   `json:"errorCount"`
			SkippedCount         int64   `json:"skippedCount"`
			TimeOutCount         int64   `json:"timeOutCount"`
			Msi                  float64 `json:"msi"`
			MutationCodeCoverage int64   `json:"mutationCodeCoverage"`
			CoveredCodeMsi       float64 `json:"coveredCodeMsi"`
		} `json:"stats"`
		Escaped   []mutestingMutant `json:"escaped"`
		Timeouted []mutestingMutant `json:"timeouted"`
		Killed    []mutestingMutant `json:"killed"`
		Errored   []mutestingMutant `json:"errored"`
	}
	strictDecode(t, raw, &doc)
	if doc.Stats.KilledCount != 2 || doc.Stats.EscapedCount != 4 || doc.Stats.TotalMutantsCount != 6 {
		t.Fatalf("stats = %+v", doc.Stats)
	}
	if len(doc.Escaped) != 4 || doc.Escaped[0].Mutator.OriginalFilePath != "calc.go" || doc.Escaped[0].Diff == "" {
		t.Fatalf("escaped = %+v", doc.Escaped)
	}
	out := stdout.String()
	if !regexp.MustCompile(`(?m)^(PASS|FAIL) ".*calc\.go\.\d+" with checksum [0-9a-f]{32}$`).MatchString(out) {
		t.Fatalf("mutant lines:\n%s", out)
	}
	if !strings.Contains(out, "The mutation score is 0.333333 (2 passed, 4 failed, 0 duplicated, 0 skipped, total is 6)\n") {
		t.Fatalf("score line:\n%s", out)
	}
}

func TestDirectivesSilenceMutants(t *testing.T) {
	src := []byte("package p\n\nfunc F(a, b int) int {\n\tx := a + b //nomutant:arithmetic-base keep\n\t//nomutant:all\n\ty := a - b\n\treturn x + y\n}\n")
	d := ParseDirectives(src, FlavorGremlins)
	if !d.Suppressed(4, "arith") || d.Suppressed(4, "cond") || !d.Suppressed(6, "cond") || d.Suppressed(7, "arith") {
		t.Fatalf("gremlins rules = %+v", d.rules)
	}
	g := ParseDirectives([]byte("package p\n\nfunc F(a int) int {\n\t//gorgon:ignore arithmetic_flip\n\treturn a + 1\n}\n"), FlavorGorgon)
	if !g.Suppressed(5, "arith") || g.Suppressed(5, "cond") {
		t.Fatalf("gorgon rules = %+v", g.rules)
	}
	m := ParseDirectives([]byte("package p\n\n// mutator-disable-func\nfunc F(a int) int {\n\treturn a + 1\n}\n"), FlavorMutesting)
	if !m.Suppressed(5, "arith") {
		t.Fatalf("go-mutesting rules = %+v", m.rules)
	}
}

func TestGorgonScoreLeavesCompileErrorsAndInvalidOut(t *testing.T) {
	run := &Run{Mutants: []Mutant{{Status: Killed}, {Status: Lived}, {Status: NotViable}, {Status: NotViable}, {Status: Errored}}}
	s := run.GorgonStats()
	if s.Score != 50 || s.CompileErrors != 2 || s.RuntimeErrors != 1 || s.Total != 5 {
		t.Fatalf("stats %+v", s)
	}
}
