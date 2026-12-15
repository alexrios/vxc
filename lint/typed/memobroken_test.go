package typed_test

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

func TestAReplayedRunStillNamesTheBrokenPackages(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/b\n\ngo 1.22\n")
	writeFile(t, filepath.Join(dir, "b.go"), "package b\n\nvar X int = \"\"\n")
	as, err := typed.Select([]string{"buildtag"})
	if err != nil {
		t.Fatal(err)
	}
	store := cache.NewMemory()
	index, err := cache.Open(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"cold", "warm"} {
		res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.CachedList{List: typed.GoList{}, Store: store, Index: index}, Store: store, Version: "v", Levers: typed.AllLevers()})
		if err != nil || len(res.Errors) > 0 {
			t.Fatal(err, res.Errors)
		}
		if !slices.Equal(res.Broken, []string{"example.com/b"}) || !slices.Equal(res.BrokenDirs, []string{dir}) {
			t.Errorf("%s run: broken %v in %v", run, res.Broken, res.BrokenDirs)
		}
	}
}
