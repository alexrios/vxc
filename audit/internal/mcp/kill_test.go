package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestKillReturnsBrief(t *testing.T) {
	root := t.TempDir()
	src := "package fx\n\nfunc Below(a, b int) bool { return a < b }\n"
	test := "package fx\n\nimport \"testing\"\n\nfunc TestBelow(t *testing.T) {\n\tif !Below(1, 2) {\n\t\tt.Fatal(\"x\")\n\t}\n}\n"
	for name, content := range map[string]string{"fx.go": src, "fx_test.go": test} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep := report.Report{Root: root, Mutation: &report.Mutation{Mutants: []report.Mutant{{ID: 3, Package: "fx", Function: "Below", File: "fx.go",
		Line: 3, Status: report.Survived, Operator: "boundary", Original: "a < b", Replacement: "a <= b", Covering: []string{"TestBelow"}}}}}
	data, _ := json.Marshal(rep)
	path := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got := drive(t, call(1, "kill", `{"report":`+quoteJSON(path)+`}`))
	text, isErr := toolText(t, got[0])
	if isErr {
		t.Fatalf("error: %s", text)
	}
	var brief struct {
		FunctionSrc   string `json:"function_source"`
		MutantDiff    string `json:"mutant_diff"`
		NearestTest   string `json:"nearest_test"`
		Prompt        string `json:"prompt"`
		VerifyCommand string `json:"verify_command"`
	}
	if err := json.Unmarshal([]byte(text), &brief); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		brief.FunctionSrc:   "func Below",
		brief.MutantDiff:    "+ a <= b",
		brief.NearestTest:   "func TestBelow",
		brief.Prompt:        "verify-test",
		brief.VerifyCommand: "-mutant 3",
	} {
		if !strings.Contains(field, want) {
			t.Fatalf("brief field %q lacks %q", field, want)
		}
	}
}

func quoteJSON(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}
