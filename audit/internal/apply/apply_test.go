package apply

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

const pTestSrc = `package p

import (
	"bytes"
	"strings"
	"testing"
	_ "unsafe"
)

func check(t *testing.T, got int) {
	t.Helper()
	if got != 3 {
		t.Fatalf("got %d", got)
	}
}

func only(t *testing.T) {
	t.Helper()
}

// TestBytes is removed by the prune.
func TestBytes(t *testing.T) {
	only(t)
	_ = bytes.NewBuffer(nil)
	check(t, Add(1, 2))
}

func TestAdd(t *testing.T) {
	check(t, Add(1, 2))
	if strings.ToUpper("a") != "A" {
		t.Fatal("upper")
	}
}
`

const goneTestSrc = `package p_test

import "testing"

func TestGone(t *testing.T) {
	t.Log("gone")
}
`

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module fixture\n\ngo 1.21\n")
	writeFile(t, filepath.Join(root, "p", "p.go"), "package p\n\nfunc Add(a, b int) int { return a + b }\n")
	writeFile(t, filepath.Join(root, "p", "p_test.go"), pTestSrc)
	writeFile(t, filepath.Join(root, "p", "gone_test.go"), goneTestSrc)
	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func provenReport(root string, proven bool) *report.Report {
	return &report.Report{Root: root, Mutation: &report.Mutation{
		Packages: []report.PackageResult{{Path: "fixture/p", Dir: "p"}},
		Prune: &report.Prune{
			Proven: proven,
			Removed: []report.TestRef{
				{Package: "fixture/p", Name: "TestBytes"},
				{Package: "fixture/p", Name: "TestGone"},
			},
		},
	}}
}

func TestPlanRefusesUnprovenPrune(t *testing.T) {
	root := fixture(t)
	before, err := os.ReadFile(filepath.Join(root, "p", "p_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = Build(provenReport(root, false))
	if err == nil || !strings.Contains(err.Error(), "not proven") {
		t.Fatalf("Plan error = %v, want a not-proven refusal", err)
	}
	after, err := os.ReadFile(filepath.Join(root, "p", "p_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("refused plan changed the file")
	}
}

func TestApplyRemovesTestsUnusedImportsAndDeletesEmptyFiles(t *testing.T) {
	root := fixture(t)
	plan, err := Build(provenReport(root, true))
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if err := Write(plan); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "p", "p_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(got)
	for _, want := range []string{"func check(", "func TestAdd(", "\"strings\"", "_ \"unsafe\"", "\"testing\""} {
		if !strings.Contains(src, want) {
			t.Errorf("remaining file lost %q:\n%s", want, src)
		}
	}
	for _, gone := range []string{"TestBytes", "\"bytes\"", "TestBytes is removed"} {
		if strings.Contains(src, gone) {
			t.Errorf("remaining file still has %q:\n%s", gone, src)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "p", "gone_test.go")); !os.IsNotExist(err) {
		t.Fatalf("gone_test.go should be deleted, stat err = %v", err)
	}
	if len(plan.Unused) != 1 || plan.Unused[0].Name != "only" {
		t.Fatalf("Unused = %+v, want only helper", plan.Unused)
	}
}

func TestRemainingPackageCompiles(t *testing.T) {
	root := fixture(t)
	plan, err := Build(provenReport(root, true))
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if err := Write(plan); err != nil {
		t.Fatalf("Write: %v", err)
	}
	copyDir := t.TempDir()
	copyTree(t, root, copyDir)
	cmd := exec.Command("go", "test", "-count=1", "-run", "^$", "./...")
	cmd.Dir = copyDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("remaining package does not compile: %v\n%s", err, out)
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, src, 0o644)
	})
	if err != nil {
		t.Fatalf("copy tree: %v", err)
	}
}

func TestCompileReportsBrokenPackage(t *testing.T) {
	root := fixture(t)
	writeFile(t, filepath.Join(root, "p", "broken_test.go"), "package p\n\nfunc TestBroken() { undefinedCall() }\n")
	if err := Compile(root, []string{"p"}); err == nil {
		t.Fatal("Compile accepted a package that does not build")
	}
}

func TestUnifiedDiffShowsRemovedLines(t *testing.T) {
	got := Unified("p/p_test.go", "a\nb\nc\n", "a\nc\n")
	for _, want := range []string{"--- a/p/p_test.go", "-b\n", " a\n", "@@ -1,3 +1,2 @@"} {
		if !strings.Contains(got, want) {
			t.Errorf("diff missing %q:\n%s", want, got)
		}
	}
	if Unified("x", "same\n", "same\n") != "" {
		t.Fatal("unchanged input produced a diff")
	}
}
