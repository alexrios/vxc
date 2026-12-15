package typed_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

type slowPutStore struct {
	inner     cache.Store
	delay     time.Duration
	failErr   error
	inFlight  atomic.Int64
	completed atomic.Int64
}

func (s *slowPutStore) Get(k cache.Key) ([]byte, bool, error) {
	return s.inner.Get(k)
}

func (s *slowPutStore) Put(k cache.Key, v []byte) error {
	s.inFlight.Add(1)
	defer s.inFlight.Add(-1)
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	if s.failErr != nil {
		return s.failErr
	}
	err := s.inner.Put(k, v)
	if err == nil {
		s.completed.Add(1)
	}
	return err
}

func writeDiamondModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/diamond\n\ngo 1.24\n",
		"a/a.go": `package a

import "fmt"

type Base struct {
	V int
}

func Logf(format string, args ...any) { _ = fmt.Sprintf(format, args...) }
`,
		"b/b.go": `package b

import "example.com/diamond/a"

type B struct {
	Base a.Base
}

func Logf(format string, args ...any) { a.Logf(format, args...) }
`,
		"c/c.go": `package c

import "example.com/diamond/a"

type C struct {
	Base a.Base
}

func UseC() a.Base { return a.Base{V: 1} }
`,
		"d/d.go": `package d

import (
	"example.com/diamond/b"
	"example.com/diamond/c"
)

func Run() int {
	x := b.B{Base: c.UseC()}
	b.Logf("%d", "not-an-int")
	return x.Base.V
}
`,
	}
	for rel, src := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAsyncSaveBarrierPersistsBeforeRunReturns(t *testing.T) {
	dir := writeDiamondModule(t)
	store := &slowPutStore{inner: cache.NewMemory(), delay: 2 * time.Millisecond}
	opts := typed.Options{
		Dir:       dir,
		Patterns:  []string{"./..."},
		Analyzers: []typed.Analyzer{typed.Registry["printf"]},
		Loader:    typed.GoList{},
		Store:     store,
		DepStore:  shared,
		Workers:   4,
		Version:   "async-test",
		Levers:    typed.AllLevers(),
	}

	res, err := typed.Run(t.Context(), opts)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.CacheErr != nil {
		t.Fatalf("unexpected CacheErr: %v", res.CacheErr)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("unexpected errors: %v", res.Errors)
	}
	if got := store.inFlight.Load(); got != 0 {
		t.Fatalf("in-flight saves still running after Run returned: %d", got)
	}
	if got := store.completed.Load(); got == 0 {
		t.Fatal("expected async saves to have persisted entries before Run returned")
	}
	if len(res.Findings) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(res.Findings), res.Findings)
	}

	res2, err := typed.Run(t.Context(), opts)
	if err != nil {
		t.Fatalf("second Run failed: %v", err)
	}
	if res2.Stats.Checked != 0 {
		t.Fatalf("expected 0 checked packages after async save barrier, got %d (checked=%v)", res2.Stats.Checked, res2.Checked)
	}
	if res2.Stats.Hits < 4 {
		t.Fatalf("expected at least 4 cache hits on second Run, got %d", res2.Stats.Hits)
	}
	if len(res2.Findings) != 1 {
		t.Fatalf("second Run got %d findings, want 1: %+v", len(res2.Findings), res2.Findings)
	}
}

func TestAsyncSaveTransitiveDepsAndRelease(t *testing.T) {
	dir := writeDiamondModule(t)
	cases := []struct {
		name          string
		sharedImports bool
		universe      bool
	}{
		{name: "shared_cold", sharedImports: true, universe: false},
		{name: "unshared_cold", sharedImports: false, universe: false},
		{name: "shared_universe", sharedImports: true, universe: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			levers := typed.AllLevers()
			levers.SharedImports = tc.sharedImports
			var u *typed.Universe
			if tc.universe {
				u = typed.NewUniverse()
			}
			opts := typed.Options{
				Dir:       dir,
				Patterns:  []string{"./..."},
				Analyzers: []typed.Analyzer{typed.Registry["printf"]},
				Loader:    typed.GoList{},
				Store:     &slowPutStore{inner: cache.NewMemory(), delay: time.Millisecond},
				DepStore:  shared,
				Workers:   4,
				Version:   "async-deps-" + tc.name,
				Levers:    levers,
				Universe:  u,
			}
			for pass := range 2 {
				res, err := typed.Run(t.Context(), opts)
				if err != nil {
					t.Fatalf("pass %d: Run failed: %v", pass, err)
				}
				if len(res.Errors) > 0 {
					t.Fatalf("pass %d: unexpected errors: %v", pass, res.Errors)
				}
				if res.CacheErr != nil {
					t.Fatalf("pass %d: unexpected CacheErr: %v", pass, res.CacheErr)
				}
				if len(res.Findings) != 1 {
					t.Fatalf("pass %d: got %d findings, want 1: %+v", pass, len(res.Findings), res.Findings)
				}
			}
		})
	}
}

func TestAsyncSavePropagatesCacheError(t *testing.T) {
	dir := writeDiamondModule(t)
	wantErr := errors.New("disk full")
	store := &slowPutStore{inner: cache.NewMemory(), delay: time.Millisecond, failErr: wantErr}
	opts := typed.Options{
		Dir:       dir,
		Patterns:  []string{"./..."},
		Analyzers: []typed.Analyzer{typed.Registry["printf"]},
		Loader:    typed.GoList{},
		Store:     store,
		DepStore:  shared,
		Workers:   4,
		Version:   "async-err",
		Levers:    typed.AllLevers(),
	}
	res, err := typed.Run(t.Context(), opts)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !errors.Is(res.CacheErr, wantErr) {
		t.Fatalf("got CacheErr=%v, want %v", res.CacheErr, wantErr)
	}
}
