package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func runFixtureMain(t *testing.T, fixture string, extra ...string) (int, string, string) {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "internal", "mutate", "testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	t.Chdir(dir)
	var stdout, stderr strings.Builder
	args := append([]string{"-mutate", "-operators", "all", "-cache", "", "-j", "2", "-format", "pretty"}, extra...)
	code := run(append(args, "./..."), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestBrokenPackageFailsTheRunAndIsListed(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	code, stdout, stderr := runFixtureMain(t, "broken")
	if code != 1 {
		t.Fatalf("exit = %d, stderr: %s", code, stderr)
	}
	for _, want := range []string{"INCOMPLETE", "without verdict", "example.com/broken/bad"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "example.com/broken/bad") {
		t.Errorf("stderr lacks the package: %s", stderr)
	}
}

func TestAllowPartialAcceptsABrokenPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	code, stdout, stderr := runFixtureMain(t, "broken", "-allow-partial")
	if code != 0 {
		t.Fatalf("exit = %d, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "without verdict") {
		t.Errorf("a partial run must still say so:\n%s", stdout)
	}
}

func TestVersionedModuleRunsClean(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	code, stdout, stderr := runFixtureMain(t, "shadow/v2")
	if code != 0 || strings.Contains(stdout, "without verdict") {
		t.Fatalf("exit = %d\n%s\n%s", code, stdout, stderr)
	}
}
