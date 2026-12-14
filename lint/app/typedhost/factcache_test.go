package typedhost

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	depSource  = "package dep\n\nimport \"fmt\"\n\nfunc Logf(format string, args ...any) { fmt.Printf(format, args...) }\n"
	rootSource = "package m\n\nimport \"example.com/dep\"\n\nfunc F() { dep.Logf(\"%d\", \"x\") }\n"
)

type factFixture struct {
	root    string
	environ []string
}

func writeAll(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newFactFixture(t *testing.T) factFixture {
	t.Helper()
	proxy := t.TempDir()
	mod := "module example.com/dep\n\ngo 1.22\n"
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for name, body := range map[string]string{"go.mod": mod, "dep.go": depSource} {
		w, err := zw.Create("example.com/dep@v1.0.0/" + name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	writeAll(t, proxy, map[string][]byte{
		"example.com/dep/@v/list":        []byte("v1.0.0\n"),
		"example.com/dep/@v/v1.0.0.info": []byte(`{"Version":"v1.0.0","Time":"2024-01-01T00:00:00Z"}`),
		"example.com/dep/@v/v1.0.0.mod":  []byte(mod),
		"example.com/dep/@v/v1.0.0.zip":  zbuf.Bytes(),
	})
	root := t.TempDir()
	writeAll(t, root, map[string][]byte{
		"go.mod": []byte("module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n"),
		"m.go":   []byte(rootSource),
	})
	env := append(os.Environ(), "GOFLAGS=-mod=mod -modcacherw", "GOPROXY=file://"+proxy, "GOSUMDB=off", "GOMODCACHE="+t.TempDir(), "GOTOOLCHAIN=local", "GOWORK=off")
	return factFixture{root: root, environ: env}
}

func (f factFixture) request(cacheDir string) typedapi.Request {
	return typedapi.Request{Root: f.root, Cwd: f.root, Names: []string{"printf"}, Loader: "go-list", CacheDir: cacheDir, Environ: f.environ}
}

func findings(t *testing.T, o typedapi.Outcome) []string {
	t.Helper()
	if len(o.Errors) > 0 {
		t.Fatalf("errors: %v", o.Errors)
	}
	var out []string
	for _, f := range o.Findings {
		out = append(out, f.Pos.Filename+":"+f.Rule+": "+f.Message)
	}
	return out
}

func runFacts(t *testing.T, r typedapi.Request) typedapi.Outcome {
	t.Helper()
	o, err := Host{}.Run(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestAWarmFactCacheWithAnEmptyPackageCacheChecksNoDependency(t *testing.T) {
	f := newFactFixture(t)
	dir := t.TempDir()
	cold := runFacts(t, f.request(dir))
	want := findings(t, cold)
	if len(want) != 1 || !strings.Contains(want[0], "printf") {
		t.Fatalf("the fixture must give one printf finding through the wrapper in the dependency: %v", want)
	}
	if cold.Stats.Checked <= cold.Stats.Roots {
		t.Fatalf("cold run %+v: the fixture has no dependency to check", cold.Stats)
	}
	for _, tier := range []string{typedapi.ProjectTier, "load", "lint"} {
		if err := os.RemoveAll(filepath.Join(dir, tier)); err != nil {
			t.Fatal(err)
		}
	}
	warm := runFacts(t, f.request(dir))
	if got := findings(t, warm); !slices.Equal(got, want) {
		t.Fatalf("warm findings %v, cold %v", got, want)
	}
	if warm.Stats.Checked != warm.Stats.Roots || warm.Stats.Hits == 0 {
		t.Fatalf("warm run %+v: want only the packages under test checked and the dependencies from the fact cache", warm.Stats)
	}
}

func TestAChangedFlagOrTagMissesTheFactCache(t *testing.T) {
	f := newFactFixture(t)
	dir := t.TempDir()
	runFacts(t, f.request(dir))
	again := runFacts(t, f.request(dir))
	if again.Stats.Hits == 0 {
		t.Fatalf("the same request missed: %+v", again.Stats)
	}
	flag := f.request(dir)
	flag.Names = []string{"printf", "lostcancel"}
	if o := runFacts(t, flag); o.Stats.Hits != 0 {
		t.Fatalf("another analyzer set reused %d entries", o.Stats.Hits)
	}
	tag := f.request(dir)
	tag.Tags = []string{"vxvet"}
	if o := runFacts(t, tag); o.Stats.Hits != 0 {
		t.Fatalf("another build tag reused %d entries", o.Stats.Hits)
	}
}

func TestATamperedRemoteEntryIsIgnoredAndTheRunIsStillCorrect(t *testing.T) {
	f := newFactFixture(t)
	backing := t.TempDir()
	srv := httptest.NewServer(cache.Handler(cache.Dir(backing)))
	defer srv.Close()
	req := f.request(t.TempDir())
	req.Remote = srv.URL
	want := findings(t, runFacts(t, req))
	tampered := 0
	err := filepath.WalkDir(backing, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 {
			return err
		}
		b[len(b)/2] ^= 0xff
		tampered++
		return os.WriteFile(p, b, 0o600)
	})
	if err != nil || tampered == 0 {
		t.Fatalf("tampered %d entries: %v", tampered, err)
	}
	req = f.request(t.TempDir())
	req.Remote = srv.URL
	o := runFacts(t, req)
	if got := findings(t, o); !slices.Equal(got, want) {
		t.Fatalf("findings with a tampered remote %v, want %v", got, want)
	}
	if o.Stats.Hits != 0 {
		t.Fatalf("%d entries of a tampered remote were used", o.Stats.Hits)
	}
}

func TestAnUnreachableRemoteNeverFailsTheRun(t *testing.T) {
	f := newFactFixture(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	remote := srv.URL
	srv.Close()
	req := f.request(t.TempDir())
	req.Remote = remote
	o := runFacts(t, req)
	if got := findings(t, o); len(got) != 1 {
		t.Fatalf("findings %v", got)
	}
}

func TestConcurrentWritersLeaveAValidFactCache(t *testing.T) {
	f := newFactFixture(t)
	dir := t.TempDir()
	want := findings(t, runFacts(t, f.request(t.TempDir())))
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, err := Host{}.Run(context.Background(), f.request(dir))
			if err != nil || len(o.Errors) > 0 {
				t.Errorf("run: %v %v", err, o.Errors)
			}
		}()
	}
	store := cache.Dir(filepath.Join(dir, "raw"))
	key := cache.Key{1}
	payloads := [][]byte{bytes.Repeat([]byte("a"), 1<<20), bytes.Repeat([]byte("b"), 1<<20)}
	for _, p := range payloads {
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 20 {
					if err := store.Put(key, p); err != nil {
						t.Errorf("put: %v", err)
					}
					if got, ok, err := store.Get(key); err != nil || ok && !slices.ContainsFunc(payloads, func(q []byte) bool { return bytes.Equal(q, got) }) {
						t.Errorf("a reader saw a torn entry: %d bytes, ok %v, err %v", len(got), ok, err)
					}
				}
			}()
		}
	}
	wg.Wait()
	warm := runFacts(t, f.request(dir))
	if got := findings(t, warm); !slices.Equal(got, want) || warm.Stats.Hits == 0 {
		t.Fatalf("after concurrent writers: findings %v (want %v), %+v", got, want, warm.Stats)
	}
}
