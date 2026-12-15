package cache_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

func TestRecallForgetsAFileThatChangedInAnyWay(t *testing.T) {
	later := time.Now().Add(time.Hour)
	for name, change := range map[string]func(t *testing.T, path string){
		"other bytes, same size and time": func(t *testing.T, path string) {
			t.Helper()
			old := stat(t, path)
			put(t, path, "two")
			if err := os.Chtimes(path, old.ModTime(), old.ModTime()); err != nil {
				t.Fatal(err)
			}
		},
		"another file renamed over it, same size and time": func(t *testing.T, path string) {
			t.Helper()
			old := stat(t, path)
			put(t, path+".new", "two")
			if err := os.Chtimes(path+".new", old.ModTime(), old.ModTime()); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".new", path); err != nil {
				t.Fatal(err)
			}
		},
		"longer": func(t *testing.T, path string) { t.Helper(); put(t, path, "three") },
		"gone": func(t *testing.T, path string) {
			t.Helper()
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file, path := filepath.Join(dir, "memo", "m"), filepath.Join(dir, "exe")
			put(t, path, "one")
			_, ok, remember := cache.Recall(file, path)
			if ok || remember([]byte("v"), later) != nil {
				t.Fatal("nothing was remembered yet")
			}
			if v, ok, _ := cache.Recall(file, path); !ok || string(v) != "v" {
				t.Fatalf("got %q %t, want what was remembered", v, ok)
			}
			if v, ok, _ := cache.Recall(file, path+".other"); ok {
				t.Fatalf("got %q for another file", v)
			}
			change(t, path)
			if v, ok, _ := cache.Recall(file, path); ok {
				t.Fatalf("got %q after the file changed", v)
			}
		})
	}
}

func TestRecallRemembersNothingItCannotTrust(t *testing.T) {
	dir := t.TempDir()
	file, path := filepath.Join(dir, "m"), filepath.Join(dir, "exe")
	put(t, path, "one")
	if _, _, remember := cache.Recall(file, path); remember([]byte("v"), time.Now()) != nil {
		t.Fatal("a file too young to trust is no error")
	}
	if _, ok, _ := cache.Recall(file, path); ok {
		t.Error("a file written within the racy window was remembered")
	}
	_, _, remember := cache.Recall(file, path)
	put(t, path, "changed")
	if err := remember([]byte("v"), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Recall(file, path); ok {
		t.Error("an answer about the file before it changed was remembered for the file after")
	}
	put(t, file, "garbage")
	if _, ok, _ := cache.Recall(file, path); ok {
		t.Error("a damaged memo was read")
	}
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}
