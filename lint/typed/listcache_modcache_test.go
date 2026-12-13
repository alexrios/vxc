package typed_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

type modCacheLister struct {
	env   typed.Env
	pkgs  []*typed.Package
	lists *int
}

func (m modCacheLister) Load(ctx context.Context, dir string, patterns []string) (typed.Env, []*typed.Package, error) {
	return m.env, m.pkgs, nil
}

func (m modCacheLister) Env(ctx context.Context, dir string) (typed.Env, error) { return m.env, nil }

func (m modCacheLister) List(ctx context.Context, dir string, patterns []string) ([]*typed.Package, error) {
	*m.lists++
	return m.pkgs, nil
}

func TestListingCacheRelistsWhenAModuleDirectoryIsMissing(t *testing.T) {
	root := t.TempDir()
	modCache := filepath.Join(root, "mod")
	depDir := filepath.Join(modCache, "example.com", "dep@v1.0.0")
	if err := os.MkdirAll(depDir, 0o750); err != nil {
		t.Fatal(err)
	}
	gomod := filepath.Join(root, "go.mod")
	if err := os.WriteFile(gomod, []byte("module example.com/m\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lists := 0
	loader := typed.CachedList{
		List: modCacheLister{
			env:   typed.Env{GoVersion: "go1.27", GOOS: "linux", GOARCH: "amd64", ModCache: modCache, GoMod: gomod, GoWork: "off"},
			pkgs:  []*typed.Package{{ID: "example.com/dep", Name: "dep", Dir: depDir, GoFiles: []string{"dep.go"}, Module: &typed.Module{Path: "example.com/dep", Version: "v1.0.0", Dir: depDir}}},
			lists: &lists,
		},
		Store: cache.NewMemory(),
	}
	load := func() {
		t.Helper()
		if _, _, err := loader.Load(context.Background(), root, []string{"./..."}); err != nil {
			t.Fatal(err)
		}
	}
	load()
	load()
	if lists != 1 {
		t.Fatalf("listed %d times with the module present; want the cached listing", lists)
	}
	if err := os.RemoveAll(depDir); err != nil {
		t.Fatal(err)
	}
	load()
	if lists != 2 {
		t.Errorf("listed %d times after the module directory vanished; want a fresh go list", lists)
	}
}
