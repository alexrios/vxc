package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzeTwiceIsByteIdentical(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test on the sample module")
	}
	sample, err := filepath.Abs(filepath.Join("..", "..", "internal", "mutate", "testdata", "sample"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	t.Chdir(sample)
	cache := t.TempDir()
	run1 := analyzeOnce(t, cache)
	run2 := analyzeOnce(t, cache)
	if !bytes.Equal(run1, run2) {
		t.Errorf("two runs differ:\n%s\n---\n%s", run1, run2)
	}
	if !strings.Contains(string(run1), `"mutants"`) {
		t.Errorf("no mutation in output:\n%s", run1)
	}
}

func analyzeOnce(t *testing.T, cache string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	var stdout, stderr strings.Builder
	args := []string{"-mutate", "-deterministic", "-cache", cache, "-j", "2", "-o", out, "./..."}
	if code := run(args, &stdout, &stderr); code > 1 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
