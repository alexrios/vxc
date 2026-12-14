package app_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestNativeBuildResolvesTheExportGraphOncePerRunAcrossLinkBatches(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a/x/x.go":      "package x\n",
		"a/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"b/x/x.go":      "package x\n",
		"b/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
		"c/x/x.go":      "package x\n",
		"c/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n",
	})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "three packages sharing a binary name")
	log := goShim(t, dir)
	code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "--", "-count=1")
	if code != 0 {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	b, _ := os.ReadFile(log)
	exports := 0
	for line := range strings.Lines(string(b)) {
		if strings.HasPrefix(line, "test ") {
			t.Errorf("spawned go test: %q", line)
		}
		if strings.HasPrefix(line, "list ") && strings.Contains(line, " -export") {
			exports++
		}
	}
	if exports != 1 {
		t.Errorf("go list -export ran %d times, want 1 (batches must share one resolution):\n%s", exports, b)
	}
}

func TestSpawnLogIgnoresGoSpawnsOfOtherDirectories(t *testing.T) {
	dir := repo(t)
	log := goShim(t, dir)
	stray := t.TempDir()
	for _, d := range []string{stray, dir} {
		cmd := exec.Command("go", "env", "GOROOT")
		cmd.Dir = d
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "env GOROOT"); n != 1 {
		t.Errorf("shim logged %d spawns, want only the one inside the repository:\n%s", n, b)
	}
}

func TestExportGraphIsResolvedOnceInEveryOfSeveralBackToBackRuns(t *testing.T) {
	for i := range 3 {
		dir := repo(t)
		write(t, dir, map[string]string{
			"go.mod":        "module example.com/m\n\ngo 1.24\n",
			"a/x/x.go":      "package x\n",
			"a/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
			"b/x/x.go":      "package x\n",
			"b/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
		})
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "two packages sharing a binary name")
		log := goShim(t, dir)
		if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "--", "-count=1"); code != 0 {
			t.Fatalf("run %d: code %d\n%s\n%s", i, code, out, errOut)
		}
		b, _ := os.ReadFile(log)
		if n := strings.Count(string(b), " -export"); n != 1 {
			t.Errorf("run %d: go list -export ran %d times, want 1:\n%s", i, n, b)
		}
	}
}

func TestScheduledBuildLoadsTheGraphWithoutGoListOrAGoTest(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { if A() != 1 { t.Fatal() } }\n",
		"a/x_test.go": "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n)\n\nfunc TestX(t *testing.T) { _ = a.A() }\n",
		"b/b.go":      "package b\n\nimport \"example.com/m/a\"\n\nvar B = a.A()\n",
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { if B != 1 { t.Fatal() } }\n",
	})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "two packages")
	log := goShim(t)
	code, out, errOut := run(t, dir, "-all", "-build", "scheduled", "-cache", t.TempDir(), "--", "-count=1")
	if code != 0 {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	b, _ := os.ReadFile(log)
	for line := range strings.Lines(string(b)) {
		if strings.HasPrefix(line, "test ") || strings.HasPrefix(line, "list ") {
			t.Errorf("spawned %q", line)
		}
	}
}
