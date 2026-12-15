package gitdiff_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/gitdiff"
)

func TestIgnoredFollowsIgnoredFilesAndNoOthers(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, d := range []string{"gen/deep", "cache"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	put(t, dir, ".gitignore", "*.env\n/gen/\n/cache/\n")
	put(t, dir, "kept.txt", "a")
	put(t, dir, "x.env", "aaaa")
	put(t, dir, "gen/deep/g.txt", "aaaa")
	put(t, dir, "cache/c", "a")
	look := func(limit int) (string, bool) {
		t.Helper()
		d, ok, err := gitdiff.Ignored(t.Context(), dir, limit, filepath.Join(dir, "cache"))
		if err != nil {
			t.Fatal(err)
		}
		return d, ok
	}
	last, ok := look(10)
	if again, _ := look(10); !ok || again != last {
		t.Fatalf("%q then %q, %t", last, again, ok)
	}
	for _, c := range []struct {
		name string
		want bool
		edit func()
	}{
		{"a tracked file", false, func() { put(t, dir, "kept.txt", "b") }},
		{"a file in a directory left out", false, func() { put(t, dir, "cache/c", "b") }},
		{"other content of the same size", true, func() { later(t, dir, "x.env", "bbbb") }},
		{"a file below an ignored directory", true, func() { later(t, dir, "gen/deep/g.txt", "bbbb") }},
		{"a new file", true, func() { put(t, dir, "gen/new", "") }},
		{"a removed file", true, func() {
			if err := os.Remove(filepath.Join(dir, "gen", "new")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		c.edit()
		got, ok := look(10)
		if !ok || (got != last) != c.want {
			t.Errorf("%s: changed %t, want %t", c.name, got != last, c.want)
		}
		last = got
	}
	if _, ok := look(3); ok {
		t.Error("above the limit there is no digest")
	}
}

func later(t *testing.T, dir, name, body string) {
	t.Helper()
	put(t, dir, name, body)
	at := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(name)), at, at); err != nil {
		t.Fatal(err)
	}
}
