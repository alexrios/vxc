package typed_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

func TestMemoSeesAnEditOfAnIgnoredFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/a\n\ngo 1.22\n")
	t.Setenv("GOOS", "linux")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	ignored := filepath.Join(dir, "a_windows.go")
	writeFile(t, ignored, "package a\n\nvar X = 1\n")
	as, err := typed.Select([]string{"buildtag"})
	if err != nil {
		t.Fatal(err)
	}
	store := cache.NewMemory()
	index, err := cache.Open(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	lint := func(s cache.Store) int {
		o := typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.CachedList{List: typed.GoList{}, Store: store, Index: index}, Version: "v", Levers: typed.AllLevers()}
		if s != nil {
			o.Store = s
		}
		res, err := typed.Run(t.Context(), o)
		if err != nil || len(res.Errors) > 0 {
			t.Fatal(err, res.Errors)
		}
		return len(res.Findings)
	}
	if n := lint(store); n != 0 {
		t.Fatalf("the clean tree has %d findings", n)
	}
	edit(t, ignored, "var X", "//go:build windows\n\nvar X")
	if cached, fresh := lint(store), lint(nil); cached != fresh || fresh == 0 {
		t.Fatalf("findings after the edit: %d with the cache, %d without", cached, fresh)
	}
}
