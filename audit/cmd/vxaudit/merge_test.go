package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func writeShard(t *testing.T, dir, name string, survivedKey string) string {
	t.Helper()
	r := report.Report{Version: report.Version, Tool: "vxaudit", Findings: []report.Finding{}, Mutation: &report.Mutation{
		Operator: "extreme", Mutants: []report.Mutant{{Key: survivedKey, Status: report.Survived}, {Key: survivedKey + "k", Status: report.Killed}},
	}}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMergeSubcommandWritesSummarizedReport(t *testing.T) {
	dir := t.TempDir()
	a, b := writeShard(t, dir, "a.json", "a"), writeShard(t, dir, "b.json", "b")
	out := filepath.Join(dir, "out.json")
	var stdout, stderr strings.Builder
	if code := run([]string{"merge", "-o", out, a, b}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got report.Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Summary.Mutants != 4 || got.Summary.Survived != 2 || got.Summary.MutationScore != 0.5 {
		t.Errorf("summary = %+v", got.Summary)
	}
}

func TestMergeSubcommandMarkdownToStdout(t *testing.T) {
	dir := t.TempDir()
	a := writeShard(t, dir, "a.json", "a")
	var stdout, stderr strings.Builder
	if code := run([]string{"merge", "-format", "md", a}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "# vxaudit report") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestMergeSubcommandErrors(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run([]string{"merge"}, &stdout, &stderr); code != 2 {
		t.Errorf("no inputs: exit %d", code)
	}
	if code := run([]string{"merge", filepath.Join(t.TempDir(), "missing.json")}, &stdout, &stderr); code != 2 {
		t.Errorf("missing input: exit %d", code)
	}
}

func TestRunDispatchesAnalyzeByDefault(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run([]string{"-format", "xml"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "-format") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestRunDispatchesEnterpriseSubcommands(t *testing.T) {
	for _, name := range []string{"mcp", "attest", "verify", "merge", "analyze"} {
		if subcommands[name] == nil {
			t.Errorf("subcommand %q not wired", name)
		}
	}
}
