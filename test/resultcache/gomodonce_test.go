package resultcache

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
)

var goMods = map[string]string{
	"a": "module ex.com/a // a\n\ngo 1.24\n\ntoolchain go1.24.1\n\ngodebug default=go1.21\n\nrequire (\n\tb.com/y v1.2.0 // indirect\n\ta.com/x v1.0.0\n)\n\nreplace a.com/x => ../x\n\nreplace b.com/y v1.2.0 => b.com/z v1.3.0\n\nexclude b.com/y v1.1.0\n\nretract [v1.0.0, v1.0.5]\n\ntool a.com/x/cmd\n\nignore ./gen\n",
	"b": "module ex.com/b\n\ngo 1.24\n\nexclude a.com/x v0.9.0\n\nretract v1.0.0\n",
	"c": "not a go.mod\n",
}

func modulesOf(tb testing.TB, n int) (pkgs []*load.Package, raw map[string][]byte) {
	tb.Helper()
	root := tb.TempDir()
	raw = map[string][]byte{}
	for name, text := range goMods {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(text), 0o600); err != nil {
			tb.Fatal(err)
		}
		raw[dir] = []byte(text)
		for i := range n {
			pkgs = append(pkgs, &load.Package{ImportPath: fmt.Sprintf("ex.com/%s/p%d", name, i), Name: "p", Dir: dir, Module: &load.Module{Path: "ex.com/" + name, Dir: dir}})
		}
	}
	return pkgs, raw
}

func TestAGoModReadOnceGivesTheHashOfOneReadForEachPackage(t *testing.T) {
	pkgs, raw := modulesOf(t, 3)
	with, without := Sources{GoMod: true, files: NewFileHashes()}, Sources{files: NewFileHashes()}
	buf := make([]byte, hashBuffer)
	for _, p := range pkgs {
		got, err := with.pkgHash(p, buf)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		fmt.Fprintf(h, "%s\n%s\n", p.ImportPath, p.Name)
		if err := hashFiles(h, p, buf); err != nil {
			t.Fatal(err)
		}
		if plain, err := without.pkgHash(p, buf); err != nil || string(plain) != string(h.Sum(nil)) {
			t.Fatalf("%s: the hash without go.mod changed: %v", p.ImportPath, err)
		}
		text := canonicalMod(raw[p.Dir])
		fmt.Fprintf(h, "go.mod %d\n", len(text))
		_, _ = io.WriteString(h, text)
		if string(got) != string(h.Sum(nil)) {
			t.Errorf("%s: the hash is not the one of its go.mod", p.ImportPath)
		}
	}
}

func TestAPackageWhoseGoModIsGoneHasNoKeyHoweverOftenAsked(t *testing.T) {
	p := &load.Package{ImportPath: "ex.com/p", Dir: t.TempDir(), Module: &load.Module{Path: "ex.com", Dir: t.TempDir()}}
	s := Sources{GoMod: true, files: NewFileHashes()}
	for range 2 {
		if _, err := s.pkgHash(p, make([]byte, hashBuffer)); err == nil {
			t.Fatal("no error")
		}
	}
}

func TestAGoModIsParsedOnceForAllPackagesOfItsModule(t *testing.T) {
	dir := t.TempDir()
	var mod strings.Builder
	mod.WriteString("module m\n\ngo 1.24\n\nrequire (\n")
	for i := range 300 {
		fmt.Fprintf(&mod, "\tex.com/r%03d v1.0.0\n", i)
	}
	mod.WriteString(")\n")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Sources{GoMod: true}
	if err := s.hashGoMod(io.Discard, dir); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(10, func() { _ = s.hashGoMod(io.Discard, dir) }); allocs > 20 {
		t.Fatalf("each more package of the module takes %.0f allocations, want the known text and no parse of 300 requirements", allocs)
	}
}
