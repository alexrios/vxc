package typedhost

import (
	"context"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestTypedPhaseDoesNotRaiseTheCollector(t *testing.T) {
	if typedMinPercent != 100 || typedMaxPercent != typedMinPercent {
		t.Fatalf("typed collector target %d..%d; a higher ceiling keeps garbage up to the heap goal", typedMinPercent, typedMaxPercent)
	}
}

func TestLeversAreTheSwitches(t *testing.T) {
	if got := slices.Sorted(maps.Keys(leverSwitches)); !slices.Equal(got, typedapi.Levers) {
		t.Fatalf("switches %v, typedapi.Levers %v", got, typedapi.Levers)
	}
}

func TestTypedOffRejectsHostedSelection(t *testing.T) {
	for _, name := range []string{"native", "native:S1038", "native:errcheck"} {
		if _, err := tune([]string{name}); err == nil || !strings.Contains(err.Error(), "unknown lever") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestConcurrentRunsKeepTheirOwnSettings(t *testing.T) {
	mk := func() string {
		d := t.TempDir()
		for name, body := range map[string]string{
			"go.mod": "module example.com/m\n\ngo 1.22\n",
			"a.go":   "package m\n\nimport \"errors\"\n\nfunc f() error { return errors.New(\"x\") }\n\nfunc g() {\n\tvar err error\n\tp := &err\n\t_ = p\n\terr = f()\n\terr = f()\n\t_ = err\n}\n",
		} {
			if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	on := map[string]map[string]any{"ineffassign": {"check-escaping-errors": true}}
	off := map[string]map[string]any{"ineffassign": {"check-escaping-errors": false}}
	root := mk()
	req := func(s map[string]map[string]any) typedapi.Request {
		return typedapi.Request{Root: root, Names: []string{"ineffassign"}, Loader: "go-list", NoCache: true, Settings: s}
	}
	solo := func(s map[string]map[string]any) int {
		o, err := Host{}.Run(context.Background(), req(s))
		if err != nil {
			t.Fatal(err)
		}
		return len(o.Findings)
	}
	wantOn, wantOff := solo(on), solo(off)
	if wantOn == wantOff {
		t.Fatalf("fixture does not tell the settings apart: %d findings both ways", wantOn)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		s, want := on, wantOn
		if i%2 == 1 {
			s, want = off, wantOff
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, err := Host{}.Run(context.Background(), req(s))
			if err != nil || len(o.Findings) != want {
				t.Errorf("run %d: %d findings, err %v, want %d", i, len(o.Findings), err, want)
			}
		}()
	}
	wg.Wait()
}

var socks atomic.Int64

func shortSock(t *testing.T) string {
	t.Helper()
	sock := filepath.Join("/tmp", "vxd-"+strconv.Itoa(os.Getpid())+"-"+strconv.FormatInt(socks.Add(1), 10)+".sock")
	_ = os.Remove(sock)
	t.Cleanup(func() { _ = os.Remove(sock) })
	return sock
}

func serveOn(t *testing.T, sock string, idle time.Duration) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- Host{}.Serve(sock, idle) }()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-done:
			t.Fatalf("daemon exited before it listened: %v", err)
		default:
		}
		if c, err := net.Dial("unix", sock); err == nil {
			_ = c.Close()
			return done
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("daemon did not start")
	return done
}

func TestSilentClientDoesNotBlockTheDaemon(t *testing.T) {
	old := requestTimeout
	requestTimeout = 200 * time.Millisecond
	t.Cleanup(func() { requestTimeout = old })
	sock := shortSock(t)
	done := serveOn(t, sock, time.Minute)
	silent, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := typedapi.Ask(conn, conn, typedapi.Request{Stop: true}); err != nil {
		t.Fatalf("second client: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestExitingDaemonKeepsASuccessorsSocket(t *testing.T) {
	sock := shortSock(t)
	oldDone := serveOn(t, sock, 300*time.Millisecond)
	if err := os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	newDone := serveOn(t, sock, time.Minute)
	if err := <-oldDone; err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("successor socket is gone: %v", err)
	}
	defer conn.Close()
	if _, err := typedapi.Ask(conn, conn, typedapi.Request{Stop: true}); err != nil {
		t.Fatal(err)
	}
	<-newDone
}

func TestReadOnlyRemoteCacheIsNeverWritten(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nfunc f() {}\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	puts := func(readOnly bool) (int, int) {
		var mu sync.Mutex
		methods := map[string]int{}
		h := cache.Handler(cache.Dir(t.TempDir()))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			methods[r.Method]++
			mu.Unlock()
			h.ServeHTTP(w, r)
		}))
		defer srv.Close()
		req := typedapi.Request{Root: root, Names: []string{"ineffassign"}, Loader: "go-list", CacheDir: t.TempDir(), Remote: srv.URL, RemoteReadOnly: readOnly}
		o, err := Host{}.Run(context.Background(), req)
		if err != nil || o.RemoteErr != "" {
			t.Fatalf("run: %v %s", err, o.RemoteErr)
		}
		return methods[http.MethodPut], methods[http.MethodGet]
	}
	if put, _ := puts(false); put == 0 {
		t.Fatal("a writing client put nothing: the fixture does not reach the remote")
	}
	if put, get := puts(true); put != 0 || get == 0 {
		t.Fatalf("read-only client: %d PUT, %d GET; want no PUT and some GET", put, get)
	}
}

func TestHostCollectFixes(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n",
		"a.go":   "package m\n\nfunc F(x interface{}) interface{} { return x }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := typedapi.Request{Root: root, Names: []string{"modernize"}, Loader: "go-list", NoCache: true}
	ro, err := Host{}.Run(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ro.Findings) == 0 || len(ro.Fixes) != 0 || len(ro.PkgNames) != 0 || len(ro.FileHashes) != 0 {
		t.Fatalf("read-only run: findings=%d fixes=%d pkgs=%v hashes=%v", len(ro.Findings), len(ro.Fixes), ro.PkgNames, ro.FileHashes)
	}
	base.CollectFixes = true
	withFixes, err := Host{}.Run(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(withFixes.Fixes) == 0 || len(withFixes.FileHashes) != 1 {
		t.Fatalf("fix run: fixes=%+v hashes=%v", withFixes.Fixes, withFixes.FileHashes)
	}
}

func TestSessionReusesCachedPackageListOnScopedPass(t *testing.T) {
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
	write("lib/lib.go", "package lib\n\nfunc Helper() int { return 1 }\n")
	write("cmd/app/main.go", "package main\n\nimport \"example.com/m/lib\"\n\nfunc f(x interface{}) int { _ = x; return lib.Helper() }\n\nfunc main() { _ = f(1) }\n")

	st := state{mem: cache.NewMemory(), universe: typed.NewUniverse(), list: &sessionListCache{}}
	call := func(patterns []string) typedapi.Outcome {
		t.Helper()
		o, err := run(t.Context(), typedapi.Request{
			Root:         root,
			Patterns:     patterns,
			Names:        []string{"modernize"},
			Loader:       "kit",
			CacheDir:     cacheDir,
			CollectFixes: true,
		}, st)
		if err != nil {
			t.Fatalf("run(%v): %v", patterns, err)
		}
		return o
	}

	o1 := call(nil)
	if len(o1.Findings) == 0 {
		t.Fatalf("pass 1: expected modernize finding on cmd/app/main.go")
	}
	if st.list.loads != 1 || st.list.reuses != 0 {
		t.Fatalf("pass 1: loads=%d reuses=%d, want 1/0", st.list.loads, st.list.reuses)
	}

	write("cmd/app/main.go", "package main\n\nimport \"example.com/m/lib\"\n\nfunc f(x any) int { _ = x; return lib.Helper() }\n\nfunc main() { _ = f(1) }\n")
	o2 := call([]string{"./cmd/app"})
	if len(o2.Findings) != 0 {
		t.Fatalf("pass 2: expected 0 findings after fix, got %+v", o2.Findings)
	}
	if o2.Stats.Roots != 1 {
		t.Fatalf("pass 2: Roots=%d, want 1", o2.Stats.Roots)
	}
	if st.list.loads != 1 || st.list.reuses != 1 {
		t.Fatalf("pass 2: loads=%d reuses=%d, want 1/1 (0 extra kit/load calls)", st.list.loads, st.list.reuses)
	}

	write("cmd/app/main.go", "package main\n\nfunc f(x interface{}) int { _ = x; return 1 }\n\nfunc main() { _ = f(1) }\n")
	o3 := call([]string{"./cmd/app"})
	if len(o3.Findings) == 0 {
		t.Fatalf("pass 3: expected modernize finding after re-introducing interface{}")
	}
	if st.list.loads != 2 || st.list.reuses != 1 {
		t.Fatalf("pass 3: loads=%d reuses=%d, want 2/1 (fallback on import change)", st.list.loads, st.list.reuses)
	}

	write("cmd/app/extra.go", "package main\n\nfunc extra() {}\n")
	_ = call([]string{"./cmd/app"})
	if st.list.loads != 3 || st.list.reuses != 1 {
		t.Fatalf("pass 4: loads=%d reuses=%d, want 3/1 (fallback on file set change)", st.list.loads, st.list.reuses)
	}
}
