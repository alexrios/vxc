package dirwatch_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/kit/dirwatch"
)

func requireSupported(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("dirwatch not supported on %s", runtime.GOOS)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWatcherCleanAndClose(t *testing.T) {
	requireSupported(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package pkg\n")

	w, err := dirwatch.New(root, dirwatch.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if w.DirCount() < 2 {
		t.Fatalf("DirCount = %d, want >= 2", w.DirCount())
	}
	if w.FDCount() == 0 {
		t.Fatal("FDCount = 0, want > 0 while open")
	}
	if !w.CoversDir(filepath.Join(root, "pkg")) {
		t.Fatal("expected watcher to cover pkg dir")
	}
	for range 5 {
		if w.Dirty() {
			t.Fatal("expected clean watcher to report !Dirty()")
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if w.FDCount() != 0 {
		t.Fatalf("FDCount after Close = %d, want 0", w.FDCount())
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if !w.Dirty() {
		t.Fatal("closed watcher must report Dirty() == true")
	}
}

func TestWatcherDetectsMutations(t *testing.T) {
	requireSupported(t)

	cases := []struct {
		name   string
		mutate func(t *testing.T, root string)
	}{
		{
			name: "file-edit",
			mutate: func(t *testing.T, root string) {
				t.Helper()
				writeFile(t, filepath.Join(root, "pkg", "a.go"), "package pkg\n\nfunc Changed() {}\n")
			},
		},
		{
			name: "file-create",
			mutate: func(t *testing.T, root string) {
				t.Helper()
				writeFile(t, filepath.Join(root, "pkg", "b.go"), "package pkg\n")
			},
		},
		{
			name: "file-delete",
			mutate: func(t *testing.T, root string) {
				t.Helper()
				if err := os.Remove(filepath.Join(root, "pkg", "a.go")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "file-rename",
			mutate: func(t *testing.T, root string) {
				t.Helper()
				if err := os.Rename(filepath.Join(root, "pkg", "a.go"), filepath.Join(root, "pkg", "a_renamed.go")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "subdir-create",
			mutate: func(t *testing.T, root string) {
				t.Helper()
				if err := os.Mkdir(filepath.Join(root, "pkg", "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.22\n")
			writeFile(t, filepath.Join(root, "pkg", "a.go"), "package pkg\n")

			w, err := dirwatch.New(root, dirwatch.Options{})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			defer func() { _ = w.Close() }()

			if w.Dirty() {
				t.Fatal("watcher dirty before mutation")
			}
			tc.mutate(t, root)
			if !w.Dirty() {
				t.Fatalf("%s: expected Dirty() == true after mutation", tc.name)
			}
		})
	}
}

func TestWatcherIgnoresGitAndVendor(t *testing.T) {
	requireSupported(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n")

	w, err := dirwatch.New(root, dirwatch.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = w.Close() }()

	if w.CoversDir(filepath.Join(root, ".git")) {
		t.Fatal(".git should not be watched")
	}
	if w.CoversDir(filepath.Join(root, "vendor")) {
		t.Fatal("vendor should not be watched")
	}

	writeFile(t, filepath.Join(root, ".git", "index.lock"), "lock")
	writeFile(t, filepath.Join(root, "vendor", "dep", "dep.go"), "package dep\n// edit\n")
	if w.Dirty() {
		t.Fatal("mutations inside .git/vendor should not flip Dirty()")
	}
}

func TestWatcherSkipsHiddenDirsButWatchesDotFiles(t *testing.T) {
	requireSupported(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, ".golangci.yml"), "version: \"2\"\n")
	for _, sub := range []string{"a", "b", "c", "d", "e"} {
		writeFile(t, filepath.Join(root, ".cache", sub, "blob.dat"), "cached")
	}

	w, err := dirwatch.New(root, dirwatch.Options{MaxDirs: 3})
	if err != nil {
		t.Fatalf("New with hidden .cache tree: %v", err)
	}
	defer func() { _ = w.Close() }()

	if w.CoversDir(filepath.Join(root, ".cache")) {
		t.Fatal(".cache should not be watched")
	}
	writeFile(t, filepath.Join(root, ".cache", "a", "new.dat"), "ignored")
	if w.Dirty() {
		t.Fatal("mutations inside hidden .cache dir should not flip Dirty()")
	}
	writeFile(t, filepath.Join(root, ".golangci.yml"), "version: \"2\"\n# edited\n")
	if !w.Dirty() {
		t.Fatal("editing dot-file .golangci.yml in watched dir must flip Dirty()")
	}
}

func TestWatcherAncestorModAndExtraDirs(t *testing.T) {
	requireSupported(t)
	parent := t.TempDir()
	sub := filepath.Join(parent, "sub")
	extra := t.TempDir()
	writeFile(t, filepath.Join(parent, "go.mod"), "module example.com/m\n\ngo 1.22\n")
	writeFile(t, filepath.Join(sub, "a.go"), "package sub\n")
	writeFile(t, filepath.Join(extra, "e.go"), "package extra\n")

	w1, err := dirwatch.New(sub, dirwatch.Options{ExtraDirs: []string{extra}})
	if err != nil {
		t.Fatalf("New w1: %v", err)
	}
	defer func() { _ = w1.Close() }()
	if w1.Dirty() {
		t.Fatal("w1 dirty before ancestor edit")
	}
	writeFile(t, filepath.Join(parent, "go.mod"), "module example.com/m\n\ngo 1.23\n")
	if !w1.Dirty() {
		t.Fatal("expected ancestor go.mod edit to flip Dirty()")
	}

	w2, err := dirwatch.New(sub, dirwatch.Options{ExtraDirs: []string{extra}})
	if err != nil {
		t.Fatalf("New w2: %v", err)
	}
	defer func() { _ = w2.Close() }()
	if w2.Dirty() {
		t.Fatal("w2 dirty before extra dir edit")
	}
	writeFile(t, filepath.Join(extra, "e.go"), "package extra\n\nfunc X() {}\n")
	if !w2.Dirty() {
		t.Fatal("expected ExtraDirs edit to flip Dirty()")
	}
}

func TestWatcherLimits(t *testing.T) {
	requireSupported(t)
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		writeFile(t, filepath.Join(root, name, "x.go"), "package x\n")
	}

	w, err := dirwatch.New(root, dirwatch.Options{MaxDirs: 2})
	if !errors.Is(err, dirwatch.ErrWatchLimit) {
		if w != nil {
			_ = w.Close()
		}
		t.Fatalf("MaxDirs=2: got err=%v, want ErrWatchLimit", err)
	}
}

func TestWatcherConcurrentDirtyAndClose(t *testing.T) {
	requireSupported(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package m\n")

	w, err := dirwatch.New(root, dirwatch.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				_ = w.Dirty()
			}
		}()
	}
	_ = w.Close()
	wg.Wait()
	if w.FDCount() != 0 {
		t.Fatalf("FDCount = %d after Close, want 0", w.FDCount())
	}
}
