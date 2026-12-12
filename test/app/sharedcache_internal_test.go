package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSharedCachesLiveInTheGoBuildCacheAndFallBackToTheResultCache(t *testing.T) {
	t.Setenv("VXTEST_VET_CACHE", "")
	t.Setenv("VXTEST_OBJECT_CACHE", "")
	t.Setenv("VXTEST_BINARY_CACHE", "")
	result := t.TempDir()
	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })
	goCache := t.TempDir()
	cases := []struct {
		name   string
		o      options
		vet    string
		object string
	}{
		{"go build cache", options{cache: result, goCache: goCache}, filepath.Join(goCache, "vxtest", "vet"), filepath.Join(goCache, "vxtest", "obj")},
		{"GOCACHE off", options{cache: result, goCache: "off"}, filepath.Join(result, "vet"), filepath.Join(result, "obj")},
		{"GOCACHE unknown", options{cache: result}, filepath.Join(result, "vet"), filepath.Join(result, "obj")},
		{"GOCACHE not a directory", options{cache: result, goCache: filepath.Join(goCache, "vxtest", "vet", "file")}, filepath.Join(result, "vet"), filepath.Join(result, "obj")},
		{"no cache", options{goCache: goCache}, "", ""},
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		cases = append(cases, struct {
			name   string
			o      options
			vet    string
			object string
		}{"read-only GOCACHE", options{cache: result, goCache: readOnly}, filepath.Join(result, "vet"), filepath.Join(result, "obj")})
	}
	if err := os.MkdirAll(filepath.Join(goCache, "vxtest", "vet"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goCache, "vxtest", "vet", "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.o.vetCache(); got != c.vet {
				t.Fatalf("vet cache = %q, want %q", got, c.vet)
			}
			wantBin := binaries(filepath.Join(filepath.Dir(c.vet), "bin"))
			if c.vet == "" {
				wantBin = ""
			}
			if got := c.o.binaries(c.o.goCache); got != wantBin {
				t.Fatalf("kept binaries = %q, want %q", got, wantBin)
			}
			objs := c.o.objects()
			switch {
			case c.object == "" && objs != nil:
				t.Fatalf("objects = %q, want none", objs.Dir())
			case c.object != "" && (objs == nil || objs.Dir() != c.object):
				t.Fatalf("objects = %v, want %q", objs, c.object)
			}
		})
	}
}
