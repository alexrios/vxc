package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func genFixture(t *testing.T) (root, reportPath string) {
	t.Helper()
	root = t.TempDir()
	files := map[string]string{
		"go.mod":     "module fx\n\ngo 1.21\n",
		"fx.go":      "package fx\n\nfunc Below(a, b int) bool { return a < b }\n",
		"fx_test.go": "package fx\n\nimport \"testing\"\n\nfunc TestWeak(t *testing.T) {\n\tif !Below(1, 2) {\n\t\tt.Fatal(\"below\")\n\t}\n}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep := report.Report{Root: root, Summary: report.Summary{Mutants: 1, Survived: 1, PseudoTested: 1}, Mutation: &report.Mutation{
		Packages: []report.PackageResult{{Path: "fx", Mutants: 1, Survived: 1}},
		Mutants: []report.Mutant{{ID: 7, Package: "fx", Function: "Below", File: "fx.go", Line: 3, Status: report.Survived,
			Operator: "boundary", Original: "a < b", Replacement: "a <= b"}},
	}}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	reportPath = filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(reportPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, reportPath
}

func runMain(args ...string) (int, string, string) {
	var out, errBuf bytes.Buffer
	code := run(args, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func TestGenDryRunProvesAndWritesNothing(t *testing.T) {
	root, reportPath := genFixture(t)
	code, out, errOut := runMain("gen", "-report", reportPath, "-dry-run", "-diff")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{"survived 1 -> 0", "killed by generated tests: 1", "+func TestBelow_vxaudit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "fx_vxaudit_test.go")); err == nil {
		t.Fatal("dry run wrote the test")
	}
}

func TestGenWritesTestAndUpdatesReport(t *testing.T) {
	root, reportPath := genFixture(t)
	if code, _, errOut := runMain("gen", "-report", reportPath); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "fx_vxaudit_test.go")); err != nil {
		t.Fatal(err)
	}
	rep, err := report.Load(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	m := rep.Mutation.Mutants[0]
	if m.Status != report.Killed || rep.Mutation.KilledByGenerated != 1 || rep.Summary.MutationScore != 1 || m.GeneratedTest == "" {
		t.Fatalf("report not updated: %+v, killed_by_generated %d, score %v", m, rep.Mutation.KilledByGenerated, rep.Summary.MutationScore)
	}
}

func TestVerifyTestPrintsVerdictAndExitCode(t *testing.T) {
	_, reportPath := genFixture(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "edge_test.go")
	weak := filepath.Join(dir, "weak_test.go")
	header := "package fx\n\nimport \"testing\"\n\n"
	os.WriteFile(good, []byte(header+"func TestEdge(t *testing.T) {\n\tif Below(2, 2) {\n\t\tt.Fatal(\"x\")\n\t}\n}\n"), 0o644)
	os.WriteFile(weak, []byte(header+"func TestWeak2(t *testing.T) {\n\tif !Below(1, 2) {\n\t\tt.Fatal(\"x\")\n\t}\n}\n"), 0o644)

	code, out, errOut := runMain("verify-test", "-report", reportPath, "-mutant", "7", "-test", good)
	var v struct{ Accepted bool }
	if err := json.Unmarshal([]byte(out), &v); err != nil || code != 0 || !v.Accepted {
		t.Fatalf("good: exit %d, out %q, err %q", code, out, errOut)
	}
	code, out, _ = runMain("verify-test", "-report", reportPath, "-mutant", "7", "-test", weak)
	if code != 1 || !strings.Contains(out, `"accepted":false`) || !strings.Contains(out, "does not kill") {
		t.Fatalf("weak: exit %d, out %q", code, out)
	}
}
