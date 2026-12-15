package build_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/build"
)

func loggedGo(t *testing.T) func() string {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> %q\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))
	return func() string {
		raw, _ := os.ReadFile(log)
		_ = os.Remove(log)
		return string(raw)
	}
}

var netFixture = fixture{goVersion: "1.27", files: map[string]string{
	"p/p.go":      "package p\n\nimport \"net/http\"\n\nvar Status = http.StatusOK\n",
	"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { t.Log(Status) }\n",
}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}

func editAndBuild(t *testing.T, dir, cache, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "p", "p.go"), []byte("package p\n\nimport \"net/http\"\n\nvar Status = http.StatusOK + "+value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin, err := scheduledBuild(t, netFixture, dir, build.NewObjects(cache, time.Now), build.Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	sameBehaviour(t, goTestBinary(t, filepath.Join(dir, "p")), bin, filepath.Join(dir, "p"))
}

func TestAScheduledBuildAfterAnEditAsksGoForNoStandardArchive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the go wrapper is a shell script")
	}
	withCgo(t)
	dir, cache := setup(t, netFixture), t.TempDir()
	log := loggedGo(t)
	editAndBuild(t, dir, cache, "1")
	if got := log(); !strings.Contains(got, "-export") {
		t.Fatalf("the first build asks go for the cgo archives of the standard library, it ran:\n%s", got)
	}
	editAndBuild(t, dir, cache, "2")
	if got := log(); strings.Contains(got, "-export") {
		t.Fatalf("the build after an edit ran go list -export again:\n%s", got)
	}
	t.Setenv("CGO_CFLAGS", "-O1 -g")
	editAndBuild(t, dir, cache, "3")
	if got := log(); !strings.Contains(got, "-export") {
		t.Fatalf("other cgo flags must not reuse the remembered archives, it ran:\n%s", got)
	}
}

func TestAScheduledBuildSurvivesALostStandardArchive(t *testing.T) {
	withCgo(t)
	dir, cache := setup(t, netFixture), t.TempDir()
	editAndBuild(t, dir, cache, "1")
	slots, err := filepath.Glob(filepath.Join(cache, "std", "*", "*.a"))
	if err != nil || len(slots) < 20 {
		t.Fatalf("%d remembered archives, want the closure of net/http: %v", len(slots), err)
	}
	for _, a := range slots {
		if err := os.Remove(a); err != nil {
			t.Fatal(err)
		}
	}
	editAndBuild(t, dir, cache, "2")
	editAndBuild(t, dir, cache, "3")
}

func TestAnArchiveLostDuringABuildLeavesThePackageToGo(t *testing.T) {
	withCgo(t)
	dir, cache := setup(t, netFixture), t.TempDir()
	editAndBuild(t, dir, cache, "1")
	if err := os.WriteFile(filepath.Join(dir, "p", "p.go"), []byte("package p\n\nimport \"net/http\"\n\nvar Status = http.StatusOK + 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	environ, pkg, objs := os.Environ(), fixturePackage(netFixture, dir), build.NewObjects(cache, time.Now)
	log := loggedGo(t)
	environ = append(environ, "PATH="+os.Getenv("PATH"))
	b, err := build.ResolveScheduled(t.Context(), pkg.Dir, environ, build.Instrument{}, []build.Package{pkg}, objs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if got := log(); strings.Contains(got, "-export") {
		t.Fatalf("the archives were not recalled, go ran:\n%s", got)
	}
	archives, err := filepath.Glob(filepath.Join(cache, "std", "*", "*.a"))
	if err != nil || len(archives) < 20 {
		t.Fatalf("%d remembered archives, want the closure of net/http: %v", len(archives), err)
	}
	for _, a := range archives {
		if err := os.Remove(a); err != nil {
			t.Fatal(err)
		}
	}
	err = build.Build(t.Context(), build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: environ, Batch: b, Objects: objs})
	if !errors.Is(err, build.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported, which hands the package to go", err)
	}
	if ce, ok := errors.AsType[*build.CompileError](err); ok {
		t.Fatalf("the lost archive is reported as a compile error of the package: %v", ce)
	}
}
