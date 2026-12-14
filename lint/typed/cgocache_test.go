package typed_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

func TestCachedCgoOutputResolvesSourcesInItsOwnDirectory(t *testing.T) {
	needCCompiler(t)
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("GOCACHE", t.TempDir())
	const mod = "module example.com/m\n\ngo 1.25.0\n"
	const body = "package p\n\n/*\n#include <stdlib.h>\n*/\nimport \"C\"\nimport \"unsafe\"\n\nfunc Free(p unsafe.Pointer) { C.free(p) }\n"
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		writeFile(t, filepath.Join(dir, "go.mod"), mod)
		writeFile(t, filepath.Join(dir, "cgo.go"), body)
	}
	checkCgoDir(t, first, true)
	if err := os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	checkCgoDir(t, second, true)
	checkCgoDir(t, second, false)
}

func checkCgoDir(t *testing.T, dir string, native bool) {
	t.Helper()
	as, err := typed.Select([]string{"govet"})
	if err != nil {
		t.Fatal(err)
	}
	levers := typed.AllLevers()
	if !native {
		as = oracletest.Hosted(as)
	}
	res, err := typed.Run(t.Context(), typed.Options{
		Dir: dir, Patterns: []string{"."}, Analyzers: as, Loader: typed.GoList{}, Workers: 2, Version: "cgo-cache", Levers: levers,
	})
	if err != nil || len(res.Errors) > 0 || len(res.Broken) > 0 || res.Uncompiled {
		t.Fatalf("native=%t dir=%s: err=%v errors=%v broken=%v uncompiled=%t", native, dir, err, res.Errors, res.Broken, res.Uncompiled)
	}
	if res.Stats.Checked == 0 {
		t.Fatalf("native=%t: the cgo package was not checked", native)
	}
	for _, f := range res.Findings {
		if f.Pos.Filename != "" && !strings.HasPrefix(f.Pos.Filename, dir+string(filepath.Separator)) {
			t.Errorf("native=%t: finding %s is outside %s", native, f.Pos.Filename, dir)
		}
	}
}
