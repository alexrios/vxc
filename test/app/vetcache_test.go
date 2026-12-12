package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVetFactsLiveInTheGoBuildCacheAndSurviveAFreshResultCache(t *testing.T) {
	env(t)
	t.Setenv("VXTEST_VET_CACHE", "")
	t.Setenv("VXTEST_OBJECT_CACHE", "")
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	dir := coverRepo(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	})
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	firstCache, secondCache := t.TempDir(), t.TempDir()
	if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", firstCache, "./..."); code != 0 {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	facts, err := filepath.Glob(filepath.Join(goCache, "vxtest", "vet", "*.vetx"))
	if err != nil || len(facts) == 0 {
		t.Fatalf("no vet facts under the go build cache: %v %v", facts, err)
	}
	if _, err := os.Stat(filepath.Join(firstCache, "vet")); err == nil {
		t.Fatal("vet facts were written to the result cache directory")
	}
	old := time.Now().Add(-time.Hour)
	for _, f := range facts {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", secondCache, "./..."); code != 0 {
		t.Fatalf("second run: code %d out %q err %q", code, out, errOut)
	}
	renewed := 0
	for _, f := range facts {
		if info, err := os.Stat(f); err == nil && info.ModTime().After(old.Add(time.Minute)) {
			renewed++
		}
	}
	if renewed < len(facts)-1 {
		t.Fatalf("a fresh result cache reused %d of %d vet facts from the go build cache (the package under test keeps one entry only a facts-only vet reads)", renewed, len(facts))
	}
}
