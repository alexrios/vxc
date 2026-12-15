package build

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTheVetCacheKeepsTargetsApart uses a package without imports: no export data of its dependencies tells targets apart.
func TestTheVetCacheKeepsTargetsApart(t *testing.T) {
	tools, dir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, "vet"), []byte("#!/bin/sh\necho vet version x\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nfunc F(x int) int { return x << 40 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := listed{listedVet: listedVet{Dir: dir, GoFiles: []string{"a.go"}}}
	seen := map[string]string{}
	for _, target := range [][2]string{{"linux", "amd64"}, {"linux", "386"}, {"windows", "amd64"}} {
		v, err := newVetter(t.Context(), Vet{Dir: filepath.Join(t.TempDir(), "vet")}, map[string]string{"GOTOOLDIR": tools, "GOVERSION": "go1.27.3", "GOOS": target[0], "GOARCH": target[1]}, os.Environ(), nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := v.config(l, "example.com/a", nil)
		if err != nil {
			t.Fatal(err)
		}
		key, err := v.key(l, cfg, []string{"-shift"}, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if other, dup := seen[key]; dup {
			t.Errorf("the verdict for %s/%s is the one for %s", target[0], target[1], other)
		}
		seen[key] = target[0] + "/" + target[1]
	}
}
