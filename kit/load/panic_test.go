package load

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/kit/safe"
)

func TestAPanicInALoaderGoroutineIsAlwaysRethrownToTheWaiter(t *testing.T) {
	l := &loader{pkgs: map[string]*Package{}, roots: map[string]bool{}, sem: make(chan struct{}, 1)}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte("package p\n\nimport _ \"example.com/missing\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := l.packageFor("m/p", dir, nil, false)
	l.wg.Wait()
	defer func() {
		r, ok := recover().(safe.PanicError)
		if !ok || r.Stack == "" {
			t.Fatalf("Wait returned and Rethrow raised %+v, want the loader goroutine's panic with its stack", r)
		}
		select {
		case <-p.done:
		default:
			t.Fatal("the package stayed open after its goroutine panicked")
		}
	}()
	l.guard.Rethrow()
	t.Fatal("the waiter saw no panic: the loader goroutine either did not panic or was recorded after wg.Done")
}
