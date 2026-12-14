package app_test

import (
	"os"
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
	log := goShim(t)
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
