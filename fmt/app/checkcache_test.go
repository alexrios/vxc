package app

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	gofumpt "mvdan.cc/gofumpt/format"

	"github.com/versatile-sh/vxc/fmt/format"
)

func countFormats(t *testing.T) *atomic.Int64 {
	t.Helper()
	t.Setenv("VXFMT_CACHE", t.TempDir())
	var n atomic.Int64
	prev := formatFile
	formatFile = func(pipe *format.Pipeline, fumpt *gofumpt.Options, c *format.Checker, path string, src []byte) ([]byte, bool, error) {
		n.Add(1)
		return prev(pipe, fumpt, c, path, src)
	}
	t.Cleanup(func() { formatFile = prev })
	return &n
}

func checkTwice(t *testing.T, dir, name string, formats *atomic.Int64) (first, second []string, firstFormats, secondFormats int64) {
	t.Helper()
	run := func() ([]string, int64) {
		formats.Store(0)
		found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), name, "strict")
		if err != nil {
			t.Fatal(err)
		}
		return reported(dir, found), formats.Load()
	}
	first, firstFormats = run()
	second, secondFormats = run()
	return first, second, firstFormats, secondFormats
}

func TestCheckFormatsNoFileOnARerunOfAnUnchangedTree(t *testing.T) {
	for _, name := range checked {
		t.Run(name, func(t *testing.T) {
			formats := countFormats(t)
			dir := checkModule(t, allFormatters, map[string]string{"a.go": "package fx\n\nvar a = 1\n", "sub/b.go": "package sub\n\nvar b = 2\n"})
			first, second, n1, n2 := checkTwice(t, dir, name, formats)
			if len(first) != 0 || len(second) != 0 {
				t.Fatalf("reported %v then %v, want nothing", first, second)
			}
			if n1 != 2 || n2 != 0 {
				t.Fatalf("formatted %d then %d files, want 2 then 0", n1, n2)
			}
		})
	}
}

func TestCheckFormatsAgainOnlyTheFileThatChanged(t *testing.T) {
	formats := countFormats(t)
	dir := checkModule(t, formattersConfig, map[string]string{"a.go": "package fx\n\nvar a = 1\n", "sub/b.go": "package sub\n\nvar b = 2\n"})
	checkTwice(t, dir, "gofmt", formats)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package fx\n\nvar a  = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, second, n1, n2 := checkTwice(t, dir, "gofmt", formats)
	want := []string{"a.go gofmt:3"}
	if !slices.Equal(first, want) || !slices.Equal(second, want) {
		t.Fatalf("reported %v then %v, want %v both times", first, second, want)
	}
	if n1 != 1 || n2 != 0 {
		t.Fatalf("formatted %d then %d files, want 1 then 0 (cached unformatted findings)", n1, n2)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package fx\n\nvar a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	third, fourth, n3, n4 := checkTwice(t, dir, "gofmt", formats)
	if len(third) != 0 || len(fourth) != 0 {
		t.Fatalf("after fix reported %v then %v, want nothing", third, fourth)
	}
	if n3 != 1 || n4 != 0 {
		t.Fatalf("after fix formatted %d then %d files, want 1 then 0", n3, n4)
	}
}

func TestCheckSeesASiblingChangeThatChangesGoimports(t *testing.T) {
	formats := countFormats(t)
	dir := checkModule(t, formattersConfig, map[string]string{
		"a.go": "package fx\n\nvar _ = strings.ToLower\n",
		"b.go": "package fx\n\ntype lower struct{}\n\nfunc (lower) ToLower() {}\n\nvar strings lower\n",
	})
	first, second, _, _ := checkTwice(t, dir, "goimports", formats)
	if len(first) != 0 || len(second) != 0 {
		t.Fatalf("reported %v then %v, want nothing while b.go declares strings", first, second)
	}
	if err := os.Remove(filepath.Join(dir, "b.go")); err != nil {
		t.Fatal(err)
	}
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "goimports", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if got := reported(dir, found); !slices.Equal(got, []string{"a.go goimports:2"}) {
		t.Fatalf("reported %v after removing b.go, want the missing import", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package fx\n\ntype lower struct{}\n\nfunc (lower) ToLower() {}\n\nvar strings lower\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err = Check(dir, filepath.Join(dir, ".golangci.yml"), "goimports", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if got := reported(dir, found); len(got) != 0 {
		t.Fatalf("reported %v after restoring b.go, want nothing", got)
	}
}

func TestCheckCacheDirFallsBackToVXCCacheDir(t *testing.T) {
	vxcDir := t.TempDir()
	fmtDir := t.TempDir()
	if got := checkCacheDir(func(k string) string {
		if k == "VXC_CACHE_DIR" {
			return vxcDir
		}
		return ""
	}); got != filepath.Join(vxcDir, "fmt") {
		t.Fatalf("with VXC_CACHE_DIR only: got %q, want %q", got, filepath.Join(vxcDir, "fmt"))
	}
	if got := checkCacheDir(func(k string) string {
		switch k {
		case "VXFMT_CACHE":
			return fmtDir
		case "VXC_CACHE_DIR":
			return vxcDir
		}
		return ""
	}); got != fmtDir {
		t.Fatalf("with both set: got %q, want VXFMT_CACHE %q", got, fmtDir)
	}
}
