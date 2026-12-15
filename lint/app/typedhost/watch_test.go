package typedhost

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestDaemonWatchFastPathHitsAndInvalidatesOnEdit(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("dirwatch not supported on %s", runtime.GOOS)
	}
	root := t.TempDir()
	cacheDir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("a.go", "package m\n\nfunc F(x interface{}) interface{} { return x }\n")
	write("sub/b.go", "package sub\n\nfunc G() int { return 1 }\n")

	watch := newDaemonWatchCache()
	defer watch.close()
	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse(), watch: watch}

	baseReq := typedapi.Request{
		Root:     root,
		Names:    []string{"modernize"},
		Loader:   "kit",
		CacheDir: cacheDir,
	}

	o1, err := run(t.Context(), baseReq, st)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if len(o1.Findings) == 0 || len(o1.Fixes) != 0 {
		t.Fatalf("run 1: findings=%d fixes=%d, want >0 findings and 0 fixes", len(o1.Findings), len(o1.Fixes))
	}
	if watch.loads != 1 || watch.hits != 0 {
		t.Fatalf("run 1: loads=%d hits=%d, want 1/0", watch.loads, watch.hits)
	}

	o2, err := run(t.Context(), baseReq, st)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !reflect.DeepEqual(o1, o2) {
		t.Fatalf("run 2 outcome mismatch:\ngot:  %+v\nwant: %+v", o2, o1)
	}
	if watch.loads != 1 || watch.hits != 1 {
		t.Fatalf("run 2: loads=%d hits=%d, want 1/1 (0 extra kit/load calls)", watch.loads, watch.hits)
	}

	o2.Findings[0].Message = "mutated"
	o2Again, err := run(t.Context(), baseReq, st)
	if err != nil {
		t.Fatalf("run 2 again: %v", err)
	}
	if !reflect.DeepEqual(o1, o2Again) {
		t.Fatal("mutating returned Outcome corrupted cached copy")
	}

	fixReq := baseReq
	fixReq.CollectFixes = true
	oFix, err := run(t.Context(), fixReq, st)
	if err != nil {
		t.Fatalf("fix run: %v", err)
	}
	if len(oFix.Fixes) == 0 || len(oFix.FileHashes) == 0 {
		t.Fatalf("fix run: expected fixes and file hashes, got fixes=%d hashes=%d", len(oFix.Fixes), len(oFix.FileHashes))
	}
	if watch.loads != 2 {
		t.Fatalf("fix run: loads=%d, want 2", watch.loads)
	}

	scopedReq := baseReq
	scopedReq.Patterns = []string{"./sub"}
	oScoped, err := run(t.Context(), scopedReq, st)
	if err != nil {
		t.Fatalf("scoped run: %v", err)
	}
	if len(oScoped.Findings) != 0 {
		t.Fatalf("scoped run: got %d findings in ./sub, want 0", len(oScoped.Findings))
	}
	if watch.loads != 3 {
		t.Fatalf("scoped run: loads=%d, want 3", watch.loads)
	}

	taggedReq := baseReq
	taggedReq.Tags = []string{"customtag"}
	if _, err := run(t.Context(), taggedReq, st); err != nil {
		t.Fatalf("tagged run: %v", err)
	}
	if watch.loads != 4 {
		t.Fatalf("tagged run: loads=%d, want 4", watch.loads)
	}

	write("a.go", "package m\n\nfunc F(x any) any { return x }\n")
	oClean, err := run(t.Context(), fixReq, st)
	if err != nil {
		t.Fatalf("post-edit run: %v", err)
	}
	if len(oClean.Findings) != 0 || len(oClean.Fixes) != 0 {
		t.Fatalf("post-edit run: expected 0 findings/fixes, got %d/%d", len(oClean.Findings), len(oClean.Fixes))
	}
	if watch.loads != 5 {
		t.Fatalf("post-edit run: loads=%d, want 5", watch.loads)
	}

	hitsBefore := watch.hits
	oClean2, err := run(t.Context(), fixReq, st)
	if err != nil {
		t.Fatalf("post-edit repeat: %v", err)
	}
	if !reflect.DeepEqual(oClean, oClean2) {
		t.Fatalf("post-edit repeat mismatch:\ngot:  %+v\nwant: %+v", oClean2, oClean)
	}
	if watch.loads != 5 || watch.hits != hitsBefore+1 {
		t.Fatalf("post-edit repeat: loads=%d hits=%d, want 5/%d", watch.loads, watch.hits, hitsBefore+1)
	}

	watch.close()
	if watch.activeFDs() != 0 {
		t.Fatalf("activeFDs after close = %d, want 0", watch.activeFDs())
	}
}

func TestDaemonWatchLRUEvictionReleasesFDs(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("dirwatch not supported on %s", runtime.GOOS)
	}
	watch := newDaemonWatchCache()
	watch.maxRoot = 2
	defer watch.close()

	mkRoot := func() string {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "a.go"), []byte("package m\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return d
	}

	r1, r2, r3 := mkRoot(), mkRoot(), mkRoot()
	w1 := watch.armBeforeRun(r1, nil)
	w2 := watch.armBeforeRun(r2, nil)
	if w1 == nil || w2 == nil {
		t.Fatal("expected watchers for r1 and r2")
	}
	w3 := watch.armBeforeRun(r3, nil)
	if w3 == nil {
		t.Fatal("expected watcher for r3")
	}
	if len(watch.roots) != 2 {
		t.Fatalf("len(watch.roots) = %d, want 2", len(watch.roots))
	}
	if w1.FDCount() != 0 {
		t.Fatalf("evicted root r1 still holds %d FDs, want 0", w1.FDCount())
	}
	watch.close()
	if watch.activeFDs() != 0 {
		t.Fatalf("activeFDs after close = %d, want 0", watch.activeFDs())
	}
}

func TestDaemonServeFastPathEndToEnd(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("dirwatch not supported on %s", runtime.GOOS)
	}
	root := t.TempDir()
	cacheDir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("a.go", "package m\n\nfunc F(x interface{}) interface{} { return x }\n")

	sock := shortSock(t)
	done := serveOn(t, sock, time.Minute)
	ask := func(req typedapi.Request) typedapi.Outcome {
		t.Helper()
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		out, err := typedapi.Ask(conn, conn, req)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		return out
	}

	req := typedapi.Request{
		Root:         root,
		Names:        []string{"modernize"},
		Loader:       "kit",
		CacheDir:     cacheDir,
		CollectFixes: true,
	}
	o1 := ask(req)
	if len(o1.Findings) == 0 || len(o1.Fixes) == 0 {
		t.Fatalf("daemon run 1: findings=%d fixes=%d, want >0", len(o1.Findings), len(o1.Fixes))
	}
	o2 := ask(req)
	if !reflect.DeepEqual(o1, o2) {
		t.Fatalf("daemon run 2 mismatch:\ngot:  %+v\nwant: %+v", o2, o1)
	}

	write("a.go", "package m\n\nfunc F(x any) any { return x }\n")
	o3 := ask(req)
	if len(o3.Findings) != 0 || len(o3.Fixes) != 0 {
		t.Fatalf("daemon run 3 after edit: findings=%d fixes=%d, want 0/0", len(o3.Findings), len(o3.Fixes))
	}

	_ = ask(typedapi.Request{Stop: true})
	if err := <-done; err != nil {
		t.Fatalf("daemon exit: %v", err)
	}
}
