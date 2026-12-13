package cgocall_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stalePathMarker = "can't parse raw cgo file"

func TestTheAnalysisIgnoresACgoCacheFilledFromARemovedDirectory(t *testing.T) {
	shared := t.TempDir()
	removed := filepath.Join(t.TempDir(), "removed")
	if err := os.CopyFS(removed, os.DirFS("testdata")); err != nil {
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

	run := exec.Command(os.Args[0], "-test.run=^Test$")
	run.Env = append(withoutEnv(os.Environ(), "GOCACHE"), "GOCACHE="+shared)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the analysis failed with a shared cache filled from a removed directory: %v\n%s", err, out)
	}
	if strings.Contains(string(out), stalePathMarker) {
		t.Fatalf("the analysis reported a stale cgo path:\n%s", out)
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
