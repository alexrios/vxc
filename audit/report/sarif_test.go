package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func sarifFixture() *Report {
	return &Report{
		Root: "/repo",
		Findings: []Finding{
			{Rule: "VXA001", Name: "no-assertion", Severity: Error, File: "pkg/a_test.go", Line: 7, Column: 6,
				Test: "TestA", Message: "test makes no assertion", Hint: "assert", Evidence: "func TestA"},
			{Rule: "VXA004", Name: "missing-helper", Severity: Warning, File: "pkg/h_test.go", Line: 3, Column: 6,
				Message: "no helper", Hint: "call Helper",
				Fix: &Fix{Explanation: "wrong line", Prompt: "p",
					Patch: "--- a/pkg/h_test.go\n+++ b/pkg/h_test.go\n@@ -3,3 +3,4 @@\n func h(t *testing.T) {\n+\tt.Helper()\n \tt.Fatal(1)\n }\n"}},
		},
		Mutation: &Mutation{
			Packages: []PackageResult{{Path: "ex/pkg", Dir: "/repo/pkg"}},
			Mutants: []Mutant{
				{Key: "k1", Function: "Parse", File: "/repo/pkg/parse.go", Line: 12, Status: Survived, Covering: []string{"TestP"}},
				{Key: "k2", Function: "Ok", File: "pkg/ok.go", Line: 1, Status: Killed},
			},
			Candidates: []DeletionCandidate{{Package: "ex/pkg", Test: "TestOld", WallMS: 90, Reason: "subsumed"}},
		},
	}
}

func decodeSARIF(t *testing.T, r *Report) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteSARIF(&buf, r); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	return doc
}

func TestWriteSARIFHasRequiredStructure(t *testing.T) {
	doc := decodeSARIF(t, sarifFixture())
	if doc["version"] != "2.1.0" || doc["$schema"] == "" {
		t.Fatalf("version/schema = %v / %v", doc["version"], doc["$schema"])
	}
	run := doc["runs"].([]any)[0].(map[string]any)
	driver := run["tool"].(map[string]any)["driver"].(map[string]any)
	if driver["name"] != "vxaudit" {
		t.Errorf("driver name = %v", driver["name"])
	}
	results := run["results"].([]any)
	if len(results) != 4 {
		t.Fatalf("results = %d, want 4 (2 findings, 1 survivor, 1 candidate)", len(results))
	}
	for _, raw := range results {
		res := raw.(map[string]any)
		if res["ruleId"] == "" || res["message"].(map[string]any)["text"] == "" {
			t.Errorf("result missing ruleId or message: %v", res)
		}
		phys := res["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)
		uri := phys["artifactLocation"].(map[string]any)["uri"].(string)
		if uri == "" || strings.HasPrefix(uri, "/") || strings.Contains(uri, "\\") {
			t.Errorf("uri = %q, want relative with forward slashes", uri)
		}
		if phys["region"].(map[string]any)["startLine"].(float64) < 1 {
			t.Errorf("startLine < 1 in %v", res)
		}
		if res["partialFingerprints"].(map[string]any)["vxaudit/v1"] == "" {
			t.Errorf("fingerprint missing in %v", res)
		}
	}
}

func TestWriteSARIFRulesAndLevels(t *testing.T) {
	doc := decodeSARIF(t, sarifFixture())
	run := doc["runs"].([]any)[0].(map[string]any)
	rules := run["tool"].(map[string]any)["driver"].(map[string]any)["rules"].([]any)
	var ids []string
	for _, raw := range rules {
		rule := raw.(map[string]any)
		ids = append(ids, rule["id"].(string))
		level := rule["defaultConfiguration"].(map[string]any)["level"]
		if level != "error" && level != "warning" && level != "note" {
			t.Errorf("%v: level %v", rule["id"], level)
		}
		if rule["properties"].(map[string]any)["tags"].([]any)[0] != "tests" {
			t.Errorf("%v: tags missing", rule["id"])
		}
		if rule["name"] == "" || rule["shortDescription"].(map[string]any)["text"] == "" {
			t.Errorf("%v: name or description missing", rule["id"])
		}
	}
	if got := strings.Join(ids, ","); got != "VXA001,VXA004,VXA100,VXA101" {
		t.Errorf("rule ids = %s", got)
	}
	results := run["results"].([]any)
	surv := results[2].(map[string]any)
	if surv["ruleId"] != "VXA100" || surv["level"] != "error" {
		t.Errorf("survivor = %v", surv)
	}
	if surv["partialFingerprints"].(map[string]any)["vxaudit/v1"] != "k1" {
		t.Errorf("survivor fingerprint = %v", surv["partialFingerprints"])
	}
	uri := surv["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)["artifactLocation"].(map[string]any)["uri"]
	if uri != "pkg/parse.go" {
		t.Errorf("survivor uri = %v, want pkg/parse.go", uri)
	}
	cand := results[3].(map[string]any)
	if cand["ruleId"] != "VXA101" || cand["level"] != "warning" {
		t.Errorf("candidate = %v", cand)
	}
	cu := cand["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)["artifactLocation"].(map[string]any)["uri"]
	if cu != "pkg" {
		t.Errorf("candidate uri = %v, want pkg", cu)
	}
}

func TestWriteSARIFFixesOnlyWithPatch(t *testing.T) {
	doc := decodeSARIF(t, sarifFixture())
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	if _, ok := results[0].(map[string]any)["fixes"]; ok {
		t.Errorf("finding without patch carries fixes")
	}
	fixes := results[1].(map[string]any)["fixes"].([]any)
	rep := fixes[0].(map[string]any)["artifactChanges"].([]any)[0].(map[string]any)["replacements"].([]any)[0].(map[string]any)
	del := rep["deletedRegion"].(map[string]any)
	if del["startLine"].(float64) != 3 || del["endLine"].(float64) != 6 {
		t.Errorf("deletedRegion = %v, want lines 3..6", del)
	}
	text := rep["insertedContent"].(map[string]any)["text"]
	if text != "func h(t *testing.T) {\n\tt.Helper()\n\tt.Fatal(1)\n}\n" {
		t.Errorf("insertedContent = %q", text)
	}
}

func TestWriteSARIFWithoutResultsKeepsEmptyArray(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteSARIF(&buf, &Report{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"results": []`) {
		t.Errorf("output = %s, want an empty results array", buf.String())
	}
}

func TestMutantFingerprintFallsBackToHash(t *testing.T) {
	r := &Report{Mutation: &Mutation{Mutants: []Mutant{{Function: "F", File: "a.go", Line: 1, Status: Survived}}}}
	res := sarifResults(r)
	if got := res[0].PartialFingerprints[fingerprint]; len(got) != 32 {
		t.Errorf("fingerprint = %q, want 32 hex chars", got)
	}
}
