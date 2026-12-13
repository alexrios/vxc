package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExportMapRoundTripsAndDropsAMapWithAMissingFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "x.a")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "m", "k.json")
	storeExportMap(path, map[string]string{"fmt": file})
	if got := loadExportMap(path); got["fmt"] != file {
		t.Fatalf("loaded %v, want fmt=%s", got, file)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if got := loadExportMap(path); got != nil {
		t.Fatalf("loaded %v for a map whose export file is gone, want nil", got)
	}
}

func TestExportCacheKeyFollowsTheModuleFilesAndRefusesLocalReplaces(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module m\n")
	write("go.sum", "")
	a := exportCacheKey(dir, options{}, loaded{env: map[string]string{}}, []string{"fmt"})
	write("go.sum", "x y z\n")
	b := exportCacheKey(dir, options{}, loaded{env: map[string]string{}}, []string{"fmt"})
	if a == "" || a == b {
		t.Fatalf("keys %q and %q must be set and differ after go.sum changes", a, b)
	}
	write("go.mod", "module m\nreplace x => ../x\n")
	if k := exportCacheKey(dir, options{}, loaded{env: map[string]string{}}, []string{"fmt"}); k != "" {
		t.Fatalf("key %q must be empty with a local replace", k)
	}
}
