package fidelity_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCgocallIgnoresACgoCacheFilledFromARemovedDirectory guards the private GOCACHE of the cgocall test.
// Remove both when golang/go#84038 is fixed.
func TestCgocallIgnoresACgoCacheFilledFromARemovedDirectory(t *testing.T) {
	shared := t.TempDir()
	binary := filepath.Join(t.TempDir(), "cgocall.test")
	build := exec.Command("go", "test", "-c", "-o", binary, "../../cgocall")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}

	removed := filepath.Join(t.TempDir(), "removed")
	if err := os.CopyFS(removed, os.DirFS(filepath.Join("..", "..", "cgocall", "testdata"))); err != nil {
		t.Fatal(err)
	}
	list := exec.Command("go", "list", "-e", "-compiled", "-test", "-export", "-deps", "-json=ImportPath", "a")
	list.Dir = filepath.Join(removed, "src")
	list.Env = append(withoutEnv(os.Environ(), "GOCACHE", "GOPATH", "GO111MODULE", "GOWORK"), "GOCACHE="+shared, "GOPATH="+removed, "GO111MODULE=off", "GOWORK=off")
	if out, err := list.CombinedOutput(); err != nil {
		t.Fatalf("go list in the directory to remove: %v\n%s", err, out)
	}
	if err := os.RemoveAll(removed); err != nil {
		t.Fatal(err)
	}

	run := exec.Command(binary, "-test.run=^Test$")
	run.Dir = filepath.Join("..", "..", "cgocall")
	run.Env = append(withoutEnv(os.Environ(), "GOCACHE"), "GOCACHE="+shared)
	out, err := run.CombinedOutput()
	if err != nil || strings.Contains(string(out), "can't parse raw cgo file") {
		t.Fatalf("the analysis failed with a shared cache filled from a removed directory: %v\n%s", err, out)
	}
}

func withoutEnv(env []string, names ...string) []string {
	var kept []string
next:
	for _, kv := range env {
		for _, n := range names {
			if strings.HasPrefix(kv, n+"=") {
				continue next
			}
		}
		kept = append(kept, kv)
	}
	return kept
}
