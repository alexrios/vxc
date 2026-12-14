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

const applyFixtureTest = `package p

import (
	"bytes"
	"testing"
)

func TestBytes(t *testing.T) {
	_ = bytes.NewBuffer(nil)
}

func TestKept(t *testing.T) {
	t.Log("kept")
}
`

func applyFixture(t *testing.T, proven bool) (root, reportPath string) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":      "module fixture\n\ngo 1.21\n",
		"p/p_test.go": applyFixtureTest,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep := report.Report{Root: root, Mutation: &report.Mutation{
		Packages: []report.PackageResult{{Path: "fixture/p", Dir: "p"}},
		Prune: &report.Prune{
			Proven:  proven,
			Removed: []report.TestRef{{Package: "fixture/p", Name: "TestBytes"}},
		},
	}}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	reportPath = filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(reportPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, reportPath
}

func TestApplyRefusesUnprovenPrune(t *testing.T) {
	root, reportPath := applyFixture(t, false)
	var out, errOut bytes.Buffer
	if code := runApply([]string{"-report", reportPath}, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "not proven") {
		t.Fatalf("stderr = %q, want a not-proven message", errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "p", "p_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != applyFixtureTest {
		t.Fatal("refused apply changed the test file")
	}
}

func TestApplyDryRunPrintsDiffAndWritesNothing(t *testing.T) {
	root, reportPath := applyFixture(t, true)
	var out, errOut bytes.Buffer
	if code := runApply([]string{"-report", reportPath, "-dry-run", "-diff"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "-func TestBytes") {
		t.Fatalf("diff missing removed test:\n%s", out.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "p", "p_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != applyFixtureTest {
		t.Fatal("dry run changed the test file")
	}
}

func TestApplyRequiresReport(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runApply(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
