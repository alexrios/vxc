package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

func TestCacheCleanRemovesOnlyWhatVxtestKeepsInTheGoBuildCache(t *testing.T) {
	env(t)
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	for _, f := range []string{"vxtest/bin/a/b", "vxtest/obj/s/x.a", "ab/cd-a"} {
		p := filepath.Join(goCache, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := app.CacheCmd(t.Context(), []string{"clean"}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), filepath.Join(goCache, "vxtest")) {
		t.Fatalf("code %d out %q err %q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(goCache, "vxtest")); err == nil {
		t.Fatal("vxtest directory still there")
	}
	if _, err := os.Stat(filepath.Join(goCache, "ab", "cd-a")); err != nil {
		t.Fatal("go's own cache entry must stay")
	}
}
