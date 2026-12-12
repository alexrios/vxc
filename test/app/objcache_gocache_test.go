package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompiledObjectsLiveInTheGoBuildCacheAndASecondFreshResultCacheCompilesNothing(t *testing.T) {
	env(t)
	dir := coverRepo(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	})
	t.Setenv("VXTEST_VET_CACHE", "")
	t.Setenv("VXTEST_OBJECT_CACHE", "")
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	firstCache, secondCache := t.TempDir(), t.TempDir()
	if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", firstCache, "./..."); code != 0 {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	objects, err := filepath.Glob(filepath.Join(goCache, "vxtest", "obj", "*", "*.a"))
	if err != nil || len(objects) == 0 {
		t.Fatalf("no compiled object under the go build cache: %v %v", objects, err)
	}
	if _, err := os.Stat(filepath.Join(firstCache, "obj")); err == nil {
		t.Fatal("compiled objects were written to the result cache directory")
	}
	old := time.Now().Add(-time.Hour)
	for _, f := range objects {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", secondCache, "./..."); code != 0 {
		t.Fatalf("second run: code %d out %q err %q", code, out, errOut)
	}
	after, err := filepath.Glob(filepath.Join(goCache, "vxtest", "obj", "*", "*.a"))
	if err != nil || len(after) != len(objects) {
		t.Fatalf("the second run compiled and kept %d new object(s)", len(after)-len(objects))
	}
	for _, f := range objects {
		if info, err := os.Stat(f); err != nil || !info.ModTime().After(old.Add(time.Minute)) {
			t.Fatalf("%s was not taken by the second run", f)
		}
	}
}
