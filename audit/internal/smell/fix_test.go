package smell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

const helperSrc = `package x

import "testing"

func check(t *testing.T, got int) {
	if got != 1 {
		t.Errorf("got %d", got)
	}
}
`

func writeSrc(t *testing.T, src string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAttachFillsEveryRule(t *testing.T) {
	var fs []report.Finding
	for id := range explanations {
		fs = append(fs, report.Finding{Rule: id, File: "x_test.go", Line: 1, Message: "m"})
	}
	Attach(t.TempDir(), fs)
	for _, f := range fs {
		if f.Fix == nil || f.Fix.Explanation == "" || !strings.Contains(f.Fix.Prompt, "x_test.go:1: m.") {
			t.Errorf("%s: Fix = %+v, want explanation and prompt", f.Rule, f.Fix)
		}
		if f.Rule != ruleMissingHelper.id && f.Fix.Patch != "" {
			t.Errorf("%s: patch = %q, want none", f.Rule, f.Fix.Patch)
		}
	}
}

func TestAttachSkipsUnknownRule(t *testing.T) {
	fs := []report.Finding{{Rule: "ZZZ"}}
	Attach(t.TempDir(), fs)
	if fs[0].Fix != nil {
		t.Errorf("Fix = %+v, want nil", fs[0].Fix)
	}
}

func TestAttachBuildsHelperPatch(t *testing.T) {
	root := writeSrc(t, helperSrc)
	fs := []report.Finding{{Rule: ruleMissingHelper.id, File: "x_test.go", Line: 5}}
	Attach(root, fs)
	want := "--- a/x_test.go\n+++ b/x_test.go\n@@ -3,6 +3,7 @@\n" +
		" import \"testing\"\n \n func check(t *testing.T, got int) {\n+\tt.Helper()\n" +
		" \tif got != 1 {\n \t\tt.Errorf(\"got %d\", got)\n \t}\n"
	if fs[0].Fix.Patch != want {
		t.Errorf("patch =\n%s\nwant\n%s", fs[0].Fix.Patch, want)
	}
}

func TestAttachHelperPatchUsesParameterName(t *testing.T) {
	root := writeSrc(t, "package x\n\nimport \"testing\"\n\nfunc check(tb testing.TB) {\n\ttb.Fatal(1)\n}\n")
	fs := []report.Finding{{Rule: ruleMissingHelper.id, File: "x_test.go", Line: 5}}
	Attach(root, fs)
	if !strings.Contains(fs[0].Fix.Patch, "+\ttb.Helper()\n") {
		t.Errorf("patch = %q, want tb.Helper insertion", fs[0].Fix.Patch)
	}
}

func TestAttachNoPatchForUnreadableFileOrOneLiner(t *testing.T) {
	root := writeSrc(t, "package x\n\nimport \"testing\"\n\nfunc check(t *testing.T) { t.Fatal(1) }\n")
	fs := []report.Finding{
		{Rule: ruleMissingHelper.id, File: "x_test.go", Line: 5},
		{Rule: ruleMissingHelper.id, File: "gone_test.go", Line: 5},
	}
	Attach(root, fs)
	for _, f := range fs {
		if f.Fix.Patch != "" {
			t.Errorf("%s: patch = %q, want none", f.File, f.Fix.Patch)
		}
	}
}
