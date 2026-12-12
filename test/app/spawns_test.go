package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func goTestSpawns(t *testing.T) func() []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the go shim is a POSIX script")
	}
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal("go is required: ", err)
	}
	shim, log := t.TempDir(), filepath.Join(t.TempDir(), "go.log")
	script := "#!/bin/sh\ncase \"$1\" in test) echo \"$@\" >> " + log + " ;; esac\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		calls, _ := os.ReadFile(log)
		return slices.DeleteFunc(strings.Split(string(calls), "\n"), func(l string) bool { return l == "" })
	}
}

func nativeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := repo(t)
	write(t, dir, files)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "native")
	t.Setenv("VXTEST_BUILD", "")
	return dir
}

func TestTheDefaultBuildNeverSpawnsGoTest(t *testing.T) {
	for name, c := range map[string]struct {
		files   map[string]string
		goflags string
		code    int
	}{
		"a module of passing packages": {},
		"a failing test":               {files: map[string]string{"r/r.go": "package r\n", "r/r_test.go": reportOrderTests}, code: 1},
		"tags in GOFLAGS": {
			files:   map[string]string{"g/on.go": "//go:build feat\n\npackage g\n\nfunc F() int { return 1 }\n", "g/g_test.go": "package g\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(F())\n\t}\n}\n"},
			goflags: "-tags=feat",
		},
		"vet off in GOFLAGS": {goflags: "-vet=off"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := nativeRepo(t, c.files)
			t.Setenv("GOFLAGS", c.goflags)
			spawns := goTestSpawns(t)
			if code, out, errOut := run(t, dir, "-all", "-cache", t.TempDir(), "--", "-count=1"); code != c.code {
				t.Fatalf("code %d, want %d\nout %q\nerr %q", code, c.code, out, errOut)
			}
			if got := spawns(); len(got) != 0 {
				t.Fatalf("the default build spawned go test: %q", got)
			}
		})
	}
}

func TestTheDefaultBuildWithRaceNeverSpawnsGoTest(t *testing.T) {
	dir := raceRepo(t)
	t.Setenv("VXTEST_BUILD", "")
	t.Setenv("GOFLAGS", "-race")
	spawns := goTestSpawns(t)
	if code, out, errOut := run(t, dir, "-all", "-cache", t.TempDir(), "./ok", "./rc", "--", "-count=1"); code != 1 {
		t.Fatalf("code %d, want 1\nout %q\nerr %q", code, out, errOut)
	}
	if got := spawns(); len(got) != 0 {
		t.Fatalf("the default build spawned go test: %q", got)
	}
}

func TestADocumentedFallbackStillBuildsWithGoTestC(t *testing.T) {
	for name, goflags := range map[string]string{
		"-mod in GOFLAGS":       "-mod=mod",
		"-buildmode in GOFLAGS": "-buildmode=default",
	} {
		t.Run(name, func(t *testing.T) {
			dir := nativeRepo(t, nil)
			t.Setenv("GOFLAGS", goflags)
			spawns := goTestSpawns(t)
			run(t, dir, "-all", "-cache", t.TempDir(), "--", "-count=1")
			if !slices.ContainsFunc(spawns(), func(call string) bool { return strings.HasPrefix(call, "test -c") }) {
				t.Fatalf("%s: expected the documented fallback to run go test -c, got %q", name, spawns())
			}
		})
	}
}
