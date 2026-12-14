package ci

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

func engageMap() selecttest.Map {
	return selecttest.Map{Version: selecttest.MapVersion, Packages: []selecttest.Package{{
		Path: "m/a",
		Tests: []selecttest.Test{
			{Name: "TestA", WallMS: 1000, Blocks: []selecttest.Block{{File: "a.go", StartLine: 1, EndLine: 5}}},
			{Name: "TestB", WallMS: 9000, Blocks: []selecttest.Block{{File: "b.go", StartLine: 1, EndLine: 5}}},
		},
	}}}
}

func TestEngageByDiffSelectsOnlyWhenTheChangeTouchesLittleOfTheSuite(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		full  int64
		want  bool
	}{
		{"change touches the short test", []string{"a.go"}, 10000, true},
		{"change touches the long test", []string{"b.go"}, 10000, false},
		{"file the map does not know", []string{"c.go"}, 10000, false},
		{"non go file", []string{"go.mod"}, 10000, false},
		{"no files", nil, 10000, false},
		{"saving below the floor", []string{"a.go"}, 1000, false},
		{"no recorded full run", []string{"a.go"}, 0, false},
	}
	for _, c := range cases {
		opts := Options{Base: "HEAD", CacheDir: t.TempDir()}
		if err := selecttest.Save(MapPath(opts.CacheDir), engageMap()); err != nil {
			t.Fatal(err)
		}
		storeFast(opts.CacheDir, fastState{FullMS: c.full})
		if _, got := engageByDiff(opts, c.files); got != c.want {
			t.Errorf("%s: engage = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEngageByDiffNeedsAMap(t *testing.T) {
	opts := Options{Base: "HEAD", CacheDir: t.TempDir()}
	storeFast(opts.CacheDir, fastState{FullMS: 10000})
	if _, got := engageByDiff(opts, []string{"a.go"}); got {
		t.Error("no map must not engage")
	}
}
