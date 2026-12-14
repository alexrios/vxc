package build_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/build"
)

func TestOverlayReplacesASourceInTheCompileAndKeysTheObjectCacheByItsContent(t *testing.T) {
	environ := env(t)
	dir := setup(t, fixtures[0])
	pkg := build.Package{ImportPath: "example.com/m/p", Dir: filepath.Join(dir, "p"), ModulePath: "example.com/m", GoVersion: "1.27",
		GoFiles: fixtures[0].goFiles, TestGoFiles: fixtures[0].testGoFiles, XTestGoFiles: fixtures[0].xtestGoFiles}
	cache := t.TempDir()
	objs := build.NewObjects(cache, time.Now)
	original := filepath.Join(pkg.Dir, "p.go")
	archives := func() int {
		t.Helper()
		matches, err := filepath.Glob(filepath.Join(cache, "*", "*.a"))
		if err != nil {
			t.Fatal(err)
		}
		return len(matches)
	}
	replacement := func(body string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "p.go")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	run := func(overlay map[string]string) (bin string, passed bool) {
		t.Helper()
		bin = filepath.Join(t.TempDir(), "p.test")
		req := build.Request{Package: pkg, Binary: bin, Work: filepath.Join(t.TempDir(), "w"), Env: environ, Objects: objs, Instrument: build.Instrument{Overlay: overlay}}
		if err := build.Build(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		return bin, exec.CommandContext(t.Context(), bin, "-test.run=^(TestAdd|TestExternal)$").Run() == nil
	}
	sub := "package p\n\nfunc Add(a, b int) int { return a - b }\n"
	other := "package p\n\nfunc Add(a, b int) int { return a - b + 0 }\n"
	if _, ok := run(nil); !ok {
		t.Fatal("the unmodified package fails its tests")
	}
	before := archives()
	binA, ok := run(map[string]string{original: replacement(sub)})
	if ok {
		t.Fatal("the overlaid Add still passes: the replacement was not compiled")
	}
	afterA := archives()
	if afterA <= before {
		t.Fatalf("archives %d after the overlay, %d before: the overlaid variant must be stored under its own key", afterA, before)
	}
	binSame, _ := run(map[string]string{original: replacement(sub)})
	if archives() != afterA {
		t.Fatalf("archives %d after an identical overlay at another path, want %d: same content must hit the cache", archives(), afterA)
	}
	a, _ := os.ReadFile(binA)
	same, _ := os.ReadFile(binSame)
	if !bytes.Equal(a, same) {
		t.Fatal("an identical overlay gave a different binary")
	}
	run(map[string]string{original: replacement(other)})
	if archives() <= afterA {
		t.Fatalf("archives %d after a different overlay, want more than %d: different content must miss the cache", archives(), afterA)
	}
}

func TestOverlayWithAnEmptyReplacementDropsTheFile(t *testing.T) {
	environ := env(t)
	dir := setup(t, fixtures[1])
	pkg := build.Package{ImportPath: "example.com/m/p", Dir: filepath.Join(dir, "p"), ModulePath: "example.com/m", GoVersion: "1.27",
		GoFiles: fixtures[1].goFiles, TestGoFiles: fixtures[1].testGoFiles}
	req := build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: filepath.Join(t.TempDir(), "w"), Env: environ,
		Instrument: build.Instrument{Overlay: map[string]string{filepath.Join(pkg.Dir, "p.go"): ""}}}
	if err := build.Build(t.Context(), req); err == nil {
		t.Fatal("a package whose only source is dropped still built: InTest is undefined without it")
	}
}

func TestAScheduledOverlayOfADependencyRecompilesEverythingThatImportsIt(t *testing.T) {
	f := fixture{name: "overlay-dep", goVersion: "1.27", files: map[string]string{
		"q/q.go":      "package q\n\nfunc V() int { return 1 }\n",
		"r/r.go":      "package r\n\nimport \"example.com/m/q\"\n\nfunc W() int { return q.V() }\n",
		"p/p.go":      "package p\n\nimport \"example.com/m/r\"\n\nfunc X() int { return r.W() }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { t.Log(\"x\", X()) }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	dir := setup(t, f)
	objs := build.NewObjects(t.TempDir(), time.Now)
	replacement := filepath.Join(t.TempDir(), "q.go")
	if err := os.WriteFile(replacement, []byte("package q\n\nfunc V() int { return 7 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		overlay map[string]string
		value   string
	}{{nil, "x 1"}, {map[string]string{filepath.Join(dir, "q", "q.go"): replacement}, "x 7"}, {nil, "x 1"}} {
		bin, err := scheduledBuild(t, f, dir, objs, build.Instrument{Overlay: want.overlay})
		if err != nil {
			t.Fatal(err)
		}
		if _, out := runBinary(t, bin, filepath.Join(dir, "p"), "-test.v=true"); !strings.Contains(out, want.value) {
			t.Fatalf("overlay %v: want %q, the binary printed:\n%s", want.overlay, want.value, out)
		}
	}
}

func TestAnOverlayOfADependencyIsRefusedWithoutTheScheduledBuild(t *testing.T) {
	environ := env(t)
	f := fixture{name: "overlay-dep-refused", goVersion: "1.27", files: map[string]string{
		"q/q.go":      "package q\n\nfunc V() int { return 1 }\n",
		"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nfunc X() int { return q.V() }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { _ = X() }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	dir := setup(t, f)
	pkg := fixturePackage(f, dir)
	in := build.Instrument{Overlay: map[string]string{filepath.Join(dir, "q", "q.go"): filepath.Join(t.TempDir(), "q.go")}}
	b, err := build.Resolve(t.Context(), pkg.Dir, environ, in, []build.Package{pkg})
	if err != nil {
		t.Fatal(err)
	}
	err = build.Build(t.Context(), build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: environ, Instrument: in, Batch: b})
	if !errors.Is(err, build.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
}

func TestAnOverlayCanAddAGoFileToThePackageUnderTestAndToADependency(t *testing.T) {
	f := fixture{name: "overlay-add", goVersion: "1.27", files: map[string]string{
		"q/q.go":      "package q\n\nfunc V() int { return 1 }\n",
		"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nfunc X() int { return q.V() + extra() }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { t.Log(\"x\", X()) }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	dir := setup(t, f)
	staged := t.TempDir()
	write := func(sub, name, body string) string {
		t.Helper()
		path := filepath.Join(staged, sub, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	overlay := map[string]string{
		filepath.Join(dir, "p", "extra.go"): write("p", "extra.go", "package p\n\nfunc extra() int { return 10 }\n"),
		filepath.Join(dir, "q", "q.go"):     write("q", "q.go", "package q\n\nfunc V() int { return Seven() }\n"),
		filepath.Join(dir, "q", "seven.go"): write("q", "seven.go", "package q\n\nfunc Seven() int { return 7 }\n"),
	}
	bin, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{Overlay: overlay})
	if err != nil {
		t.Fatal(err)
	}
	if _, out := runBinary(t, bin, filepath.Join(dir, "p"), "-test.v=true"); !strings.Contains(out, "x 17") {
		t.Fatalf("the binary printed:\n%s", out)
	}
}
