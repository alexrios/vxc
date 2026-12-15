package cache_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

func TestChangedSinceSeesAWriteAndARenameThatKeepsAnOldTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if !cache.ChangedSince(path, now.Add(-time.Minute)) || cache.ChangedSince(path, now.Add(time.Minute)) {
		t.Error("a write is a change after an earlier time and not after a later one")
	}
	old := now.Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if !cache.ChangedSince(path, now.Add(-time.Minute)) {
		if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			t.Skip("this file system keeps no change time")
		}
		t.Fatal("a file system that keeps a change time must report a write as a change")
	}
	if !cache.ChangedSince(dir, now.Add(-time.Minute)) || cache.ChangedSince(filepath.Join(dir, "gone"), now.Add(-time.Minute)) {
		t.Error("a directory with a new entry changed, and a missing path tells nothing")
	}
}
