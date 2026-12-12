package build

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheGoEnvFileFollowsTheUserFileThenGoRootGoEnv(t *testing.T) {
	dir, goroot := t.TempDir(), t.TempDir()
	user := filepath.Join(dir, "env")
	if err := os.WriteFile(user, []byte("# note\nCGO_CFLAGS=-O1\nCGO_LDFLAGS=\nlower=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goroot, "go.env"), []byte("CGO_CFLAGS=-O3\nCGO_LDFLAGS=-s\nCGO_CXXFLAGS=-W\nGOPROXY=p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := goEnvFile(user, goroot)
	want := map[string]string{"CGO_CFLAGS": "-O1", "CGO_LDFLAGS": "", "CGO_CXXFLAGS": "-W", "GOPROXY": "p"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if off := goEnvFile("off", goroot); off["CGO_CFLAGS"] != "-O3" {
		t.Errorf("GOENV=off must still read GOROOT/go.env, got %v", off)
	}
}
