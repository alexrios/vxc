package cache_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/fmt/cache"
)

func record(t *testing.T, mtime, now time.Time, scope cache.Scope) (string, *cache.Cache, os.FileInfo) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	c := cache.Open(filepath.Join(dir, "cache"), "ns", func() time.Time { return now })
	c.Put(path, info, c.ContentKey("", []byte("package a\n")), true, scope)
	return path, c, info
}

func rewrite(t *testing.T, path, data string, mtime time.Time) os.FileInfo {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func needCtime(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the cache reads the change time on linux and darwin only")
	}
}

func TestStatDistrustsAnEntryRecordedWithinTheRacyWindow(t *testing.T) {
	mtime := time.Now()
	path, c, _ := record(t, mtime, time.Now(), cache.Any)
	info := rewrite(t, path, "package b\n", mtime)
	if v := c.Stat(path, info, false); v != cache.Unknown {
		t.Fatalf("same-size rewrite with the same mtime in the racy window: got %v, want Unknown", v)
	}
	if v := c.Content(path, info, c.ContentKey("", []byte("package b\n")), false); v != cache.Unknown {
		t.Fatalf("content of the rewrite: got %v, want Unknown", v)
	}
}

func TestStatTrustsAnEntryRecordedAfterTheRacyWindow(t *testing.T) {
	path, c, info := record(t, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), cache.Any)
	if v := c.Stat(path, info, false); v != cache.Clean {
		t.Fatalf("got %v, want Clean", v)
	}
}

func TestStatDistrustsAnEntryWhoseCtimeIsWithinTheRacyWindow(t *testing.T) {
	needCtime(t)
	old := time.Now().Add(-time.Hour)
	path, c, info := record(t, old, time.Now(), cache.Any)
	if v := c.Stat(path, info, false); v != cache.Unknown {
		t.Fatalf("mtime set back but ctime fresh at record time: got %v, want Unknown", v)
	}
}

func TestStatSeesASameSizeRewriteWithTheMtimeSetBack(t *testing.T) {
	needCtime(t)
	old := time.Now().Add(-time.Hour)
	path, c, _ := record(t, old, time.Now().Add(time.Hour), cache.Any)
	time.Sleep(50 * time.Millisecond)
	info := rewrite(t, path, "package b\n", old)
	if v := c.Stat(path, info, false); v != cache.Unknown {
		t.Fatalf("same size and mtime, new content and ctime: got %v, want Unknown", v)
	}
}

func TestANamedScopeVerdictAnswersOnlyANamedFile(t *testing.T) {
	path, c, info := record(t, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), cache.Named)
	if v := c.Stat(path, info, false); v != cache.Unknown {
		t.Fatalf("named-file verdict answered a walk by stat: got %v, want Unknown", v)
	}
	if v := c.Content(path, info, c.ContentKey("", []byte("package a\n")), false); v != cache.Unknown {
		t.Fatalf("named-file verdict answered a walk by content: got %v, want Unknown", v)
	}
	if v := c.Stat(path, info, true); v != cache.Clean {
		t.Fatalf("same scope: got %v, want Clean", v)
	}
}

func TestAnAnyScopeVerdictAnswersBothRuns(t *testing.T) {
	path, c, info := record(t, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), cache.Any)
	if c.Stat(path, info, true) != cache.Clean || c.Stat(path, info, false) != cache.Clean {
		t.Fatal("a non-generated file's verdict did not answer both named and walked runs")
	}
}

func TestForgetDirRestampsTheSiblingsAfterAWrite(t *testing.T) {
	old := time.Now().Add(-time.Hour)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("package a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Hour)
	c := cache.Open(filepath.Join(dir, "cache"), "ns", func() time.Time { return now })
	c.Put(a, info, c.ContentKey("", []byte("package a\n")), false, cache.Any)
	if got := c.Stat(a, info, true); got != cache.Clean {
		t.Fatalf("before the write: got %v, want Clean", got)
	}
	rewrite(t, b, "package a\n\nvar x = 1\n", old)
	c.ForgetDir(b)
	if got := c.Stat(a, info, true); got != cache.Unknown {
		t.Fatalf("after a sibling write: got %v, want Unknown", got)
	}
}

func TestUnformattedLinesRoundTripThroughStatContentAndDisk(t *testing.T) {
	old := time.Now().Add(-time.Hour)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	src := []byte("package a\n\nvar x  = 1\n")
	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Hour)
	cacheDir := filepath.Join(dir, "cache")
	c := cache.Open(cacheDir, "ns", func() time.Time { return now })
	want := []int{3, 9}
	k := c.ContentKey("mod", src)
	c.PutUnformattedLines(path, info, k, true, cache.Any, want)
	want[0] = 99

	if err := c.Save(nil); err != nil {
		t.Fatal(err)
	}
	reopened := cache.Open(cacheDir, "ns", func() time.Time { return now })
	if v, got := reopened.StatLines(path, info, false); v != cache.Unformatted || !slices.Equal(got, []int{3, 9}) {
		t.Fatalf("StatLines = (%v, %v), want (Unformatted, [3 9])", v, got)
	}
	if v, got := reopened.ContentLines(path, info, k, false); v != cache.Unformatted || !slices.Equal(got, []int{3, 9}) {
		t.Fatalf("ContentLines = (%v, %v), want (Unformatted, [3 9])", v, got)
	}
	newInfo := rewrite(t, path, "package a\n\nvar x = 1\n", time.Now())
	if v, got := reopened.StatLines(path, newInfo, false); v != cache.Unknown || got != nil {
		t.Fatalf("after edit StatLines = (%v, %v), want (Unknown, nil)", v, got)
	}
	if v, got := reopened.ContentLines(path, newInfo, reopened.ContentKey("mod", []byte("package a\n\nvar x = 1\n")), false); v != cache.Unknown || got != nil {
		t.Fatalf("after edit ContentLines = (%v, %v), want (Unknown, nil)", v, got)
	}
}
