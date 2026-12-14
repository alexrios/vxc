package prof

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shapeLine(t *testing.T, out string) string {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "SHAPE ") {
			return l
		}
	}
	t.Fatalf("no SHAPE line in:\n%s", out)
	return ""
}

func TestATestSeesTheSameProcessShapeAsUnderGoTest(t *testing.T) {
	root := fixtureRoot(t)
	pkgDir := filepath.Join(root, "envshape")
	bin := filepath.Join(t.TempDir(), "envshape.test")
	build := exec.Command("go", "test", "-vet=off", "-c", "-o", bin, "./envshape")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	o := Options{Root: root, Timeout: time.Hour}
	spec, cleanup := exactSpec(t.Context(), o, bin, pkgDir, "^TestShape$")
	defer cleanup()
	out := t.TempDir()
	spec.Extra = allocExactArgs(o, out, 0)
	spec.Verbose = true
	mem := strings.TrimPrefix(spec.Extra[0], "-test.memprofile=")

	t.Cleanup(func() { _ = os.Remove(filepath.Join(root, "envshape.test")) })
	native := exec.Command("go", "test", "-vet=off", "-count=1", "-run", "^TestShape$", "-v", "-memprofile", mem, "-memprofilerate", "1", "fixture/envshape")
	native.Dir = root
	native.Env = append(os.Environ(), spec.Env...)
	if out, err := native.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s", err, out)
	}
	native = exec.Command(native.Path, native.Args[1:]...)
	native.Dir, native.Env = root, append(os.Environ(), spec.Env...)
	nativeOut, err := native.CombinedOutput()
	if err != nil {
		t.Fatalf("go test: %v\n%s", err, nativeOut)
	}
	run, err := Exec(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	got, want := shapeLine(t, run.Output), shapeLine(t, string(nativeOut))
	if got != want {
		t.Fatalf("test sees a different process under vxprof:\n vxprof  %s\n go test %s", got, want)
	}
}
