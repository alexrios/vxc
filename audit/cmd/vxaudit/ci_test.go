package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ciFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":      "module example.com/fx\n\ngo 1.22\n",
		"a/a.go":      "package a\n\nfunc Add(x, y int) int { return x + y }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestCIWritesEveryFormatFromOnePass(t *testing.T) {
	dir := ciFixture(t)
	t.Chdir(dir)
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte("package a\n\nfunc Add(x, y int) int { return y + x }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"ci", "-base", "HEAD", "-cache", filepath.Join(out, "state"), "-mutate=false", "-format", "md",
		"-emit", "junit=" + filepath.Join(out, "r.xml"), "-emit", "sarif=" + filepath.Join(out, "r.sarif"), "-emit", "ai=" + filepath.Join(out, "r.ai")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 tests in 1 packages, 0 failed, 0 flaky") {
		t.Errorf("markdown lacks the test counts:\n%s", stdout.String())
	}
	xml, err := os.ReadFile(filepath.Join(out, "r.xml"))
	if err != nil || !strings.Contains(string(xml), `name="TestAdd"`) {
		t.Errorf("junit lacks the test case: %v\n%s", err, xml)
	}
	for _, f := range []string{"r.sarif", "r.ai"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s not written: %v", f, err)
		}
	}
}

func TestCIFailsOnAFailingTestAndReportsItAsFinding(t *testing.T) {
	dir := ciFixture(t)
	t.Chdir(dir)
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte("package a\n\nfunc Add(x, y int) int { return x - y }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"ci", "-base", "HEAD", "-cache", filepath.Join(t.TempDir(), "state"), "-format", "json", "-retries", "0"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"VXA400"`) || !strings.Contains(stderr.String(), "tests failed") {
		t.Errorf("failing test not reported as VXA400 with a gate reason:\n%s\n%s", stdout.String(), stderr.String())
	}
}
