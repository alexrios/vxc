package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/resultcache"
)

func cgoKey(t *testing.T, env map[string]string, dir string) string {
	t.Helper()
	return cgoCacheKey(t, env, dir).String()
}

func cgoCacheKey(t *testing.T, env map[string]string, dir string) cache.Key {
	t.Helper()
	mc := filepath.Join(dir, "mod")
	lib := filepath.Join(mc, "x")
	if err := os.MkdirAll(lib, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "x.go"), []byte("package x\n\n/*\n#cgo LDFLAGS: -lm\n*/\nimport \"C\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "_testmain.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	x := &load.Package{ImportPath: "example.com/x", Name: "x", Dir: lib, Cgo: true, CgoFiles: []string{"x.go"}, GoFiles: []string{"x.go"}, Module: &load.Module{Path: "example.com/x", Version: "v1.0.0"}}
	main := &load.Package{ImportPath: "example.com/x.test", Name: "main", Dir: lib, GoFiles: []string{"_testmain.go"}, Imported: []*load.Package{x}}
	ld := loaded{res: &load.Result{Packages: []*load.Package{x, main}}, env: env, hashes: resultcache.NewFileHashes(), dir: dir}
	env["GOMODCACHE"] = mc
	keys, _ := sourceKeys(goFlags{}, ld, []*load.Package{x}, false)
	k, ok := keys["example.com/x"]
	if !ok {
		t.Fatal("a module-cache cgo package linking only libc must be keyed")
	}
	return k
}

func writeCompiler(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestCgoKeyFollowsEveryCompilerOnTheCommand(t *testing.T) {
	dir := t.TempDir()
	cc, wrapper, cxx := filepath.Join(dir, "gcc"), filepath.Join(dir, "ccache"), filepath.Join(dir, "g++")
	writeCompiler(t, cc, "#!/bin/sh\n")
	writeCompiler(t, wrapper, "#!/bin/sh\n")
	writeCompiler(t, cxx, "#!/bin/sh\n")
	env := func() map[string]string { return map[string]string{"CC": wrapper + " " + cc, "CXX": cxx} }
	base := cgoKey(t, env(), dir)
	if cgoKey(t, env(), dir) != base {
		t.Fatal("the key must be stable for an unchanged toolchain")
	}
	for name, path := range map[string]string{"the wrapped compiler": cc, "the wrapper": wrapper, "the C++ compiler": cxx} {
		writeCompiler(t, path, "#!/bin/sh\nexit 1\n")
		if cgoKey(t, env(), dir) == base {
			t.Fatalf("upgrading %s must change the key", name)
		}
		base = cgoKey(t, env(), dir)
	}
	removed := env()
	removed["CC"] = "gcc-that-does-not-exist"
	if cgoKey(t, removed, dir) == base {
		t.Fatal("a different compiler must change the key")
	}
}

func TestCompilerIdentityResolvesARelativeCompilerFromTheBuildDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tools"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeCompiler(t, filepath.Join(dir, "tools", "cc"), "#!/bin/sh\n")
	rel := filepath.Join(".", "tools", "cc")
	if got := compilerIdentity(rel, dir, nil); got == rel {
		t.Fatalf("relative compiler not resolved against the build directory: %q", got)
	}
	writeCompiler(t, filepath.Join(dir, "tools", "cc"), "#!/bin/sh\nexit 1\n")
	if compilerIdentity(rel, dir, nil) == compilerIdentity(rel, t.TempDir(), nil) {
		t.Fatal("the identity must depend on the build directory for a relative compiler")
	}
}

func TestCgoToolchainSaltHoldsTheHeaderAndLibrarySearchEnvironment(t *testing.T) {
	salt := cgoToolchainSalt(map[string]string{}, t.TempDir(), []string{"CPATH=/a", "HOME=/h", "SDKROOT=/s"})
	want := map[string]bool{"env:CPATH=/a": true, "env:SDKROOT=/s": true}
	for _, l := range salt[2:] {
		delete(want, l)
	}
	if len(want) != 0 {
		t.Fatalf("salt misses %v: %v", want, salt)
	}
}
